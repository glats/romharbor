package romsource

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romsource/homebrewhubapi"
	"app.ddd/internal/domain/rom/catalog"
)

var (
	_ adapter.RomSource           = (*HomebrewHub)(nil)
	_ adapter.RomPlatformResolver = (*HomebrewHub)(nil)
)

const (
	homebrewHubName             = "homebrewhub"
	homebrewHubIDPrefix         = homebrewHubName + ":"
	homebrewHubMaxResponseBytes = 8 << 20
	homebrewHubMaxPages         = 1000
	// homebrewHubWorkers is how many pages are requested at once. The provider
	// answers more parallel requests slower in total.
	homebrewHubWorkers = 4
)

// homebrewHubPlatforms maps a platform slug to the name the provider uses.
var homebrewHubPlatforms = map[string]string{
	"gb":  "GB",
	"gbc": "GBC",
	"gba": "GBA",
	"nes": "NES",
}

// HomebrewHub serves the homebrew games of the Homebrew Hub community archive.
type HomebrewHub struct {
	HTTPClient homebrewhubapi.HttpRequestDoer
	BaseURL    string
	// TTL is how long a platform stays cached in memory. A platform takes one
	// request per ten games, and a failure of another source must not repeat them.
	TTL time.Duration

	mu     sync.Mutex
	cached map[string]homebrewHubListing
}

type homebrewHubListing struct {
	games   []catalog.Game
	fetched time.Time
}

type HomebrewHubOption func(*HomebrewHub)

func WithHomebrewHubBaseURL(baseURL string) HomebrewHubOption {
	return func(h *HomebrewHub) { h.BaseURL = baseURL }
}

func WithHomebrewHubTTL(ttl time.Duration) HomebrewHubOption {
	return func(h *HomebrewHub) { h.TTL = ttl }
}

// NewHomebrewHub returns the Homebrew Hub source.
func NewHomebrewHub(client homebrewhubapi.HttpRequestDoer, options ...HomebrewHubOption) *HomebrewHub {
	h := &HomebrewHub{
		HTTPClient: client,
		BaseURL:    "https://hh3.gbdev.io",
		TTL:        time.Hour,
		cached:     map[string]homebrewHubListing{},
	}
	for _, option := range options {
		option(h)
	}
	return h
}

// Name identifies the source.
func (h *HomebrewHub) Name() string { return homebrewHubName }

// Platforms lists the platforms the archive covers.
func (h *HomebrewHub) Platforms() []string {
	return slices.Sorted(maps.Keys(homebrewHubPlatforms))
}

// ResolvePlatform reads the platform from a game ID.
func (h *HomebrewHub) ResolvePlatform(_ context.Context, id string) (string, bool, error) {
	rest, ok := strings.CutPrefix(id, homebrewHubIDPrefix)
	if !ok {
		return "", false, nil
	}
	slug, _, _ := strings.Cut(rest, "/")
	if _, known := homebrewHubPlatforms[slug]; !known {
		return "", false, nil
	}
	return slug, true, nil
}

// Search returns the games that match the query.
func (h *HomebrewHub) Search(ctx context.Context, q catalog.Query) ([]catalog.Game, error) {
	slugs := []string{q.Platform()}
	if q.Platform() == "" {
		slugs = h.Platforms()
	}
	var games []catalog.Game
	for _, slug := range slugs {
		found, err := h.platformGames(ctx, slug)
		if err != nil {
			return nil, fmt.Errorf("homebrewhub %s: %w", slug, err)
		}
		games = append(games, found...)
	}
	games = catalog.FilterByTitle(games, q.Text())
	catalog.SortByTitle(games)
	return catalog.Page(games, q.Offset(), q.Limit()), nil
}

func (h *HomebrewHub) platformGames(ctx context.Context, slug string) ([]catalog.Game, error) {
	h.mu.Lock()
	listing, ok := h.cached[slug]
	h.mu.Unlock()
	if ok && time.Since(listing.fetched) < h.TTL {
		return listing.games, nil
	}

	platform, ok := catalog.PlatformBySlug(slug)
	if _, served := homebrewHubPlatforms[slug]; !ok || !served {
		return nil, fmt.Errorf("unknown platform %q", slug)
	}
	entries, err := h.entries(ctx, homebrewHubPlatforms[slug])
	if err != nil {
		return nil, err
	}
	games := h.gamesOf(platform, entries)

	h.mu.Lock()
	h.cached[slug] = homebrewHubListing{games: games, fetched: time.Now()}
	h.mu.Unlock()
	return games, nil
}

// entries returns every entry of a platform. One failed page fails the whole
// platform, so an incomplete listing is never cached as a complete one.
func (h *HomebrewHub) entries(ctx context.Context, platform string) ([]homebrewhubapi.Entry, error) {
	if h.HTTPClient == nil {
		return nil, errors.New("no HTTP client is configured")
	}
	client, err := homebrewhubapi.NewClient(h.BaseURL, homebrewhubapi.WithHTTPClient(h.HTTPClient))
	if err != nil {
		return nil, err
	}
	first, err := homebrewHubPage(ctx, client, platform, 1)
	if err != nil {
		return nil, err
	}
	if first.PageTotal < 1 || first.PageTotal > homebrewHubMaxPages {
		return nil, fmt.Errorf("page count %d is out of range", first.PageTotal)
	}

	pages := make([][]homebrewhubapi.Entry, first.PageTotal)
	pages[0] = first.Entries
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var last atomic.Int64
	last.Store(1)
	var wg sync.WaitGroup
	for range homebrewHubWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				number := int(last.Add(1))
				if number > len(pages) {
					return
				}
				page, err := homebrewHubPage(ctx, client, platform, number)
				if err != nil {
					cancel(err)
					return
				}
				pages[number-1] = page.Entries
			}
		}()
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return slices.Concat(pages...), nil
}

func homebrewHubPage(ctx context.Context, client *homebrewhubapi.Client, platform string, number int) (*homebrewhubapi.EntryPage, error) {
	resp, err := client.SearchEntries(ctx, &homebrewhubapi.SearchEntriesParams{
		Platform: platform,
		Typetag:  "game",
		Sort:     "slug",
		Order:    "asc",
		Page:     number,
	})
	if err != nil {
		return nil, fmt.Errorf("page %d: %w", number, err)
	}
	if resp.StatusCode != 200 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("page %d: %s", number, resp.Status)
	}
	resp.Body = boundBody(resp.Body, homebrewHubMaxResponseBytes)
	forceJSONContentType(resp.Header)
	parsed, err := homebrewhubapi.ParseSearchEntriesResponse(resp)
	if err != nil {
		return nil, fmt.Errorf("page %d: %w", number, err)
	}
	return parsed.JSON200, nil
}

func (h *HomebrewHub) gamesOf(platform catalog.Platform, entries []homebrewhubapi.Entry) []catalog.Game {
	seen := map[string]bool{}
	var games []catalog.Game
	skipped, unlicensed := 0, 0
	for _, entry := range entries {
		if seen[entry.Slug] {
			continue
		}
		seen[entry.Slug] = true
		game, ok := h.gameOf(platform, entry)
		if !ok {
			skipped++
			continue
		}
		if entry.License == "" && entry.GameLicense == "" {
			unlicensed++
		}
		games = append(games, game)
	}
	slog.Info("homebrewhub platform listed", "platform", platform.Slug(),
		"games", len(games), "without_license", unlicensed, "without_rom", skipped)
	return games
}

func (h *HomebrewHub) gameOf(platform catalog.Platform, entry homebrewhubapi.Entry) (catalog.Game, bool) {
	published, ok := homebrewHubROM(platform, entry.Files)
	if !ok || !catalog.IsPlainName(entry.Slug) {
		return catalog.Game{}, false
	}
	fileURL, ok := homebrewHubFileURL(h.BaseURL, entry, published)
	if !ok {
		return catalog.Game{}, false
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = entry.Slug
	}
	// Several entries publish the same file name, so the slug names the file.
	name := entry.Slug + cartridgeExtension(platform.Slug(), published)
	return catalog.NewGame(
		catalog.WithGameID(homebrewHubIDPrefix+platform.Slug()+"/"+entry.Slug),
		catalog.WithGameSource(homebrewHubName),
		catalog.WithGamePlatform(platform.Slug()),
		catalog.WithGameTitle(title),
		catalog.WithGamePageURL("https://hh.gbdev.io/game/"+url.PathEscape(entry.Slug)),
		catalog.WithGameFiles([]catalog.File{catalog.NewFile(
			catalog.WithFileName(name),
			catalog.WithFileURL(fileURL),
			catalog.WithFileArchive(catalog.IsArchive(name)),
		)}),
	), true
}

// homebrewHubROM picks the file to install: the default playable ROM, then any
// playable one, then any other file the platform can install.
func homebrewHubROM(platform catalog.Platform, files []homebrewhubapi.EntryFile) (string, bool) {
	best, bestRank := "", 0
	for _, file := range files {
		ext := cartridgeExtension(platform.Slug(), file.Filename)
		rank := 0
		switch {
		case platform.Accepts(ext):
			rank = 2
		case catalog.ArchiveExtension(ext):
			rank = 1
		default:
			continue
		}
		if file.Playable {
			rank += 4
		}
		if file.Default {
			rank += 2
		}
		if rank > bestRank {
			best, bestRank = file.Filename, rank
		}
	}
	return best, bestRank > 0
}

func homebrewHubFileURL(baseURL string, entry homebrewhubapi.Entry, file string) (string, bool) {
	segments := append([]string{entry.Basepath, "entries", entry.Slug}, strings.Split(file, "/")...)
	for i, segment := range segments {
		if !catalog.IsPlainName(segment) {
			return "", false
		}
		segments[i] = url.PathEscape(segment)
	}
	return strings.TrimRight(baseURL, "/") + "/static/" + strings.Join(segments, "/"), true
}
