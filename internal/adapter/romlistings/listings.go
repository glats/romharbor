package romlistings

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
	"golang.org/x/sync/singleflight"
)

// Listings serves the games of the configured sources and keeps what they
// answered: each platform listing is fresh for ttl, stays on disk, and is
// served stale when the sources fail.
type Listings struct {
	sources *sourceListings
	cache   adapter.RomListingCache
	ttl     time.Duration
	now     func() time.Time

	mu       sync.RWMutex
	listings map[string]catalog.Listing

	flights singleflight.Group
}

var _ adapter.RomListings = (*Listings)(nil)

// Option changes how Listings is built.
type Option func(*Listings)

// WithClock sets the clock that decides whether a cached listing is fresh.
func WithClock(now func() time.Time) Option {
	return func(l *Listings) { l.now = now }
}

func WithCoverURLResolver(resolver adapter.RomCoverURLResolver) Option {
	return func(l *Listings) { l.sources.covers = resolver }
}

func NewListings(sources []adapter.RomSource, cache adapter.RomListingCache, ttl time.Duration, options ...Option) *Listings {
	l := &Listings{
		sources:  &sourceListings{registry: newRegistry(sources, DefaultSourceTimeout)},
		cache:    cache,
		ttl:      ttl,
		now:      time.Now,
		listings: map[string]catalog.Listing{},
	}
	for _, option := range options {
		option(l)
	}
	return l
}

func (l *Listings) PlatformCounts(ctx context.Context) ([]catalog.PlatformCount, error) {
	out := []catalog.PlatformCount{}
	var errs []error
	for _, p := range catalog.Platforms() {
		count, err := l.Count(ctx, p.Slug())
		if err != nil {
			slog.Error("platform count failed", "platform", p.Slug(), "error", err)
			if last, ok := l.lastKnownCount(p.Slug()); ok {
				out = append(out, catalog.NewPlatformCount(p, last))
			} else {
				errs = append(errs, fmt.Errorf("count %s: %w", p.Slug(), err))
			}
			continue
		}
		out = append(out, catalog.NewPlatformCount(p, count))
	}
	if len(out) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

// ObtainPlatformListing returns every game of a platform, or of all platforms
// when the platform is empty.
func (l *Listings) ObtainPlatformListing(ctx context.Context, platform string) (catalog.GamePage, error) {
	return l.listing(ctx, platform)
}

// SearchSources asks the sources that can search for the text. Games found
// this way are remembered so they can be resolved by ID later.
func (l *Listings) SearchSources(ctx context.Context, text, platform string) (catalog.GamePage, error) {
	return l.sources.search(ctx, text, platform)
}

func (l *Listings) Count(ctx context.Context, platform string) (int, error) {
	listing, err := l.listing(ctx, platform)
	if err != nil {
		return 0, err
	}
	return len(listing.Games()), nil
}

func (l *Listings) Game(ctx context.Context, id string) (catalog.Game, bool, error) {
	if game, ok := l.sources.resolve(id); ok {
		return game, true, nil
	}
	platform, ok, err := l.sources.resolvePlatform(ctx, id)
	if err != nil {
		return catalog.Game{}, false, err
	}
	if ok {
		listing, err := l.listing(ctx, platform)
		if err != nil {
			return catalog.Game{}, false, err
		}
		if game, found := gameOfID(listing.Games(), id); found {
			return game, true, nil
		}
	}
	if game, ok := l.knownGame(id); ok {
		return game, true, nil
	}
	return catalog.Game{}, false, nil
}

func (l *Listings) knownGame(id string) (catalog.Game, bool) {
	for _, p := range catalog.Platforms() {
		l.mu.RLock()
		listing, ok := l.listings[p.Slug()]
		l.mu.RUnlock()
		if ok {
			if game, found := gameOfID(listing.Games(), id); found {
				return game, true
			}
		}
		stored, err := l.cache.Load(p.Slug())
		if err != nil {
			continue
		}
		if game, found := gameOfID(stored.Games(), id); found {
			return game, true
		}
	}
	return catalog.Game{}, false
}

func gameOfID(games []catalog.Game, id string) (catalog.Game, bool) {
	for _, game := range games {
		if game.ID() == id {
			return game, true
		}
	}
	return catalog.Game{}, false
}

func (l *Listings) listing(ctx context.Context, platform string) (catalog.GamePage, error) {
	if _, ok := catalog.PlatformBySlug(platform); platform != "" && !ok {
		return catalog.GamePage{}, catalog.ErrUnknownPlatform
	}
	l.mu.RLock()
	cached, ok := l.listings[platform]
	l.mu.RUnlock()
	if ok && l.fresh(cached) {
		return catalog.NewGamePage(cached.Games(), nil), nil
	}
	if err := ctx.Err(); err != nil {
		return catalog.GamePage{}, err
	}
	ch := l.flights.DoChan(platform, func() (any, error) {
		return l.refresh(ctx, platform)
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return catalog.GamePage{}, res.Err
		}
		return res.Val.(catalog.GamePage), nil
	case <-ctx.Done():
		return catalog.GamePage{}, ctx.Err()
	}
}

func (l *Listings) refresh(ctx context.Context, platform string) (catalog.GamePage, error) {
	l.mu.RLock()
	cached, ok := l.listings[platform]
	l.mu.RUnlock()
	disk, err := l.cache.Load(platform)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Error("listing cache entry unusable", "platform", platform, "error", err)
		}
	} else if l.fresh(disk) {
		l.remember(platform, disk)
		return catalog.NewGamePage(disk.Games(), nil), nil
	}

	page, err := l.sources.fetch(ctx, platform)
	if err != nil {
		if ok {
			return catalog.NewGamePage(cached.Games(), page.FailedSources()), nil
		}
		return page, err
	}
	fresh := catalog.NewListing(l.now(), page.Games())
	if len(page.FailedSources()) == 0 {
		l.remember(platform, fresh)
		if err := l.cache.Store(platform, fresh); err != nil {
			slog.Error("listing cache write failed", "platform", platform, "error", err)
		}
	}
	return page, nil
}

func (l *Listings) lastKnownCount(platform string) (int, bool) {
	l.mu.RLock()
	cached, ok := l.listings[platform]
	l.mu.RUnlock()
	if ok {
		return len(cached.Games()), true
	}
	disk, err := l.cache.Load(platform)
	if err != nil {
		return 0, false
	}
	return len(disk.Games()), true
}

func (l *Listings) remember(platform string, listing catalog.Listing) {
	l.mu.Lock()
	l.listings[platform] = listing
	l.mu.Unlock()
}

// emptyListingTTL is how long a listing without games is trusted: an empty
// answer usually means a source was missing or did not serve the platform yet,
// so it must not hide a corrected source for the whole ttl.
const emptyListingTTL = 5 * time.Minute

func (l *Listings) fresh(listing catalog.Listing) bool {
	ttl := l.ttl
	if len(listing.Games()) == 0 && ttl > emptyListingTTL {
		ttl = emptyListingTTL
	}
	return l.now().Sub(listing.Fetched()) < ttl
}
