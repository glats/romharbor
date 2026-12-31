package romlistings

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romsource"
	"app.ddd/internal/domain/rom/catalog"
)

func TestUnknownPlatformRejectedBeforeSourcesAndCache(t *testing.T) {
	listings := NewListings(nil, nil, 0)
	for _, platform := range []string{"../neighbor", "unknown"} {
		for _, text := range []string{"", "mario"} {
			if _, err := listings.ObtainPlatformListing(context.Background(), platform); !errors.Is(err, catalog.ErrUnknownPlatform) {
				t.Errorf("ObtainPlatformListing(%q) error = %v", platform, err)
			}
			if _, err := listings.SearchSources(context.Background(), text, platform); !errors.Is(err, catalog.ErrUnknownPlatform) {
				t.Errorf("SearchSources(%q, %q) error = %v", text, platform, err)
			}
		}
		if _, err := listings.Count(context.Background(), platform); !errors.Is(err, catalog.ErrUnknownPlatform) {
			t.Errorf("Count(%q) error = %v", platform, err)
		}
	}
}

func TestEmptyPlatformListsEverySource(t *testing.T) {
	listings := NewListings([]adapter.RomSource{gameSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("g"), catalog.WithGameTitle("G"))}}}, &memoryCache{}, time.Hour)

	page, err := listings.ObtainPlatformListing(context.Background(), "")

	if err != nil || len(page.Games()) != 1 {
		t.Fatalf("ObtainPlatformListing() = %+v, %v", page, err)
	}
}

func TestSearchOnlySourceRetainsResultsWithoutPollutingListing(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprintf("mixed=%v", mixed), func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("q") != "mario" {
					t.Errorf("query = %q", r.URL.RawQuery)
				}
				_, _ = w.Write([]byte(`<a href="/Nintendo/Super%20Nintendo%20Entertainment%20System/Mario.7z">Mario.7z</a>`))
			}))
			defer upstream.Close()
			source := romsource.NewLolRoms(upstream.Client())
			source.BaseURL = upstream.URL
			sources := []adapter.RomSource{source}
			if mixed {
				sources = append(sources, gameSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("listed"), catalog.WithGameTitle("Mario Listed"))}})
			}
			listings := NewListings(sources, &memoryCache{}, time.Hour)
			page, err := listings.SearchSources(context.Background(), "mario", "snes")
			listed := 0
			if mixed {
				listed = 1
			}
			if err != nil || len(page.Games()) != 1 {
				t.Fatalf("ObtainPlatformListing() = %+v, %v", page, err)
			}
			count, err := listings.Count(context.Background(), "snes")
			if err != nil || count != listed {
				t.Fatalf("Count() = %d, %v; query polluted listing", count, err)
			}
			for _, game := range page.Games() {
				if game.Source() != "lolroms" {
					continue
				}
				if got, ok, err := listings.Game(context.Background(), game.ID()); err != nil || !ok || got.ID() != game.ID() {
					t.Fatalf("Game() = %+v, %v, %v", got, ok, err)
				}
			}
		})
	}
}

func TestStaleListingServedWhenSourcesFail(t *testing.T) {
	source := &flakySource{}
	listings := NewListings([]adapter.RomSource{source}, &memoryCache{}, time.Nanosecond)
	if _, err := listings.ObtainPlatformListing(context.Background(), "snes"); err != nil {
		t.Fatalf("first ObtainPlatformListing() error = %v", err)
	}

	source.down = true
	page, err := listings.ObtainPlatformListing(context.Background(), "snes")
	if err != nil {
		t.Fatalf("ObtainPlatformListing() error = %v, want stale fallback", err)
	}
	if len(page.Games()) != 1 || page.Games()[0].ID() != "old" {
		t.Fatalf("ObtainPlatformListing() = %+v, want the stale listing", page)
	}
}

func TestCacheWriteFailureKeepsTheFetchedGamesAndIsLogged(t *testing.T) {
	logs := captureLogs(t)
	listings := NewListings([]adapter.RomSource{gameSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("g"), catalog.WithGameTitle("G"))}}}, failingStoreCache{}, time.Hour)

	games, err := listings.ObtainPlatformListing(context.Background(), "snes")
	if err != nil {
		t.Fatalf("ObtainPlatformListing() error = %v, want the fetched games", err)
	}
	if len(games.Games()) != 1 || games.Games()[0].ID() != "g" {
		t.Fatalf("ObtainPlatformListing() = %+v, want the fetched game", games)
	}
	count, err := listings.Count(context.Background(), "snes")
	if err != nil || count != 1 {
		t.Fatalf("Count() = %d, %v; want the fetched count", count, err)
	}
	if got := logLines(logs.String(), "disk full"); got != 1 {
		t.Fatalf("logged %d cache write failures, want 1: %s", got, logs.String())
	}
}

func TestPlatformCountsLogsAFailingPlatformAndKeepsTheCachedCount(t *testing.T) {
	logs := captureLogs(t)
	cache := &listingCache{listings: map[string]catalog.Listing{
		"gb": catalog.NewListing(time.Now().Add(-48*time.Hour), []catalog.Game{catalog.NewGame(catalog.WithGameID("cached"), catalog.WithGameTitle("Cached"))}),
	}}
	sources := []adapter.RomSource{
		platformSource{platforms: []string{"snes"}, games: []catalog.Game{catalog.NewGame(catalog.WithGameID("live"), catalog.WithGameTitle("Live"))}},
		platformSource{platforms: []string{"gb"}, err: errors.New("upstream unavailable")},
	}
	listings := NewListings(sources, cache, time.Hour)

	counts, err := listings.PlatformCounts(context.Background())
	if err != nil {
		t.Fatalf("PlatformCounts() error = %v", err)
	}

	got := map[string]int{}
	for _, c := range counts {
		got[c.Platform().Slug()] = c.Count()
	}
	if got["gb"] != 1 {
		t.Errorf("gb count = %d, want the cached count 1", got["gb"])
	}
	if got["snes"] != 1 {
		t.Errorf("snes count = %d, want the live count 1", got["snes"])
	}
	if failed := logLines(logs.String(), "platform count failed", "platform=gb"); failed != 1 {
		t.Errorf("logged %d failures for gb, want 1: %s", failed, logs.String())
	}
	if failed := logLines(logs.String(), "platform count failed", "platform=snes"); failed != 0 {
		t.Errorf("logged %d failures for snes, want 0: %s", failed, logs.String())
	}
}

func TestUnusableCacheEntryIsLoggedAndTreatedAsAMiss(t *testing.T) {
	logs := captureLogs(t)
	cache := &listingCache{loadErr: errors.New("cache entry is corrupt")}
	listings := NewListings([]adapter.RomSource{gameSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("g"), catalog.WithGameTitle("G"))}}}, cache, time.Hour)

	games, err := listings.ObtainPlatformListing(context.Background(), "snes")
	if err != nil {
		t.Fatalf("ObtainPlatformListing() error = %v, want the fetched games", err)
	}
	if len(games.Games()) != 1 || games.Games()[0].ID() != "g" {
		t.Fatalf("ObtainPlatformListing() = %+v, want the fetched game", games)
	}
	if got := logLines(logs.String(), "cache entry is corrupt"); got != 1 {
		t.Fatalf("logged %d unusable cache entries, want 1: %s", got, logs.String())
	}
}

func TestMissingCacheEntryIsNotLogged(t *testing.T) {
	logs := captureLogs(t)
	listings := NewListings([]adapter.RomSource{gameSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("g"), catalog.WithGameTitle("G"))}}}, &listingCache{}, time.Hour)

	games, err := listings.ObtainPlatformListing(context.Background(), "snes")

	if err != nil || len(games.Games()) != 1 {
		t.Fatalf("ObtainPlatformListing() = %+v, %v; want the fetched game", games, err)
	}
	if strings.Contains(logs.String(), "cache") {
		t.Fatalf("a missing cache entry was logged: %s", logs.String())
	}
}

type resolvingSource struct {
	gameSource
	game catalog.Game
}

func (resolvingSource) SearchOnly() bool { return true }

func (r resolvingSource) ResolveGame(id string) (catalog.Game, bool) {
	return r.game, id == r.game.ID()
}

type stubCoverURL struct{}

func (stubCoverURL) CoverURL(platform catalog.Platform, title string) string {
	return "https://covers.example/" + platform.Slug() + "/" + title + ".png"
}

func TestGameIsResolvedByItsSourceWithoutAPriorSearch(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("found:1"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Found Game"))
	listings := NewListings([]adapter.RomSource{resolvingSource{game: game}}, &memoryCache{}, time.Hour, WithCoverURLResolver(stubCoverURL{}))

	got, ok, err := listings.Game(context.Background(), game.ID())

	if err != nil || !ok || got.ID() != game.ID() {
		t.Fatalf("Game() = %+v, %v, %v", got, ok, err)
	}
	if got.Cover() == "" {
		t.Errorf("Game() has no cover: %+v", got)
	}
	if _, ok, _ := listings.Game(context.Background(), "found:other"); ok {
		t.Error("an ID no source resolves was found")
	}
}

func TestListingFreshnessFollowsTheInjectedClock(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	source := &verifierSource{name: "good"}
	listings := NewListings([]adapter.RomSource{source}, &memoryCache{}, time.Hour, WithClock(func() time.Time { return now }))
	fetch := func() {
		t.Helper()
		if _, err := listings.ObtainPlatformListing(context.Background(), "snes"); err != nil {
			t.Fatalf("ObtainPlatformListing() error = %v", err)
		}
	}

	fetch()
	now = now.Add(time.Hour - time.Nanosecond)
	fetch()
	if got := source.calls.Load(); got != 1 {
		t.Fatalf("source asked %d times before the TTL elapsed, want 1", got)
	}
	now = now.Add(time.Nanosecond)
	fetch()
	if got := source.calls.Load(); got != 2 {
		t.Fatalf("source asked %d times once the TTL elapsed, want 2", got)
	}
}

type switchableSource struct {
	games []catalog.Game
	calls int
}

func (s *switchableSource) Name() string        { return "switchable" }
func (s *switchableSource) Platforms() []string { return nil }
func (s *switchableSource) Search(context.Context, catalog.Query) ([]catalog.Game, error) {
	s.calls++
	return s.games, nil
}

type storingCache struct {
	listing catalog.Listing
	ok      bool
}

func (c *storingCache) Load(string) (catalog.Listing, error) {
	if !c.ok {
		return catalog.Listing{}, fmt.Errorf("cache: %w", fs.ErrNotExist)
	}
	return c.listing, nil
}

func (c *storingCache) Store(_ string, listing catalog.Listing) error {
	c.listing, c.ok = listing, true
	return nil
}

func TestAnEmptyListingIsAskedAgainSoonInsteadOfStayingEmptyForTheWholeTTL(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	source := &switchableSource{}
	listings := NewListings([]adapter.RomSource{source}, &storingCache{}, 24*time.Hour, WithClock(func() time.Time { return now }))
	obtain := func() int {
		t.Helper()
		page, err := listings.ObtainPlatformListing(context.Background(), "ps2")
		if err != nil {
			t.Fatalf("ObtainPlatformListing() error = %v", err)
		}
		return len(page.Games())
	}

	if got := obtain(); got != 0 {
		t.Fatalf("got %d games, want 0", got)
	}
	now = now.Add(emptyListingTTL - time.Second)
	obtain()
	if source.calls != 1 {
		t.Fatalf("source asked %d times inside the empty TTL, want 1", source.calls)
	}

	source.games = []catalog.Game{catalog.NewGame(catalog.WithGameID("a"), catalog.WithGameTitle("A"))}
	now = now.Add(time.Second)
	if got := obtain(); got != 1 {
		t.Fatalf("got %d games once the empty TTL elapsed, want 1", got)
	}
}

func TestAnEmptyListingStoredOnDiskIsNotTrustedForTheWholeTTL(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cache := &storingCache{ok: true, listing: catalog.NewListing(now.Add(-time.Hour), nil)}
	source := &switchableSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("a"), catalog.WithGameTitle("A"))}}
	listings := NewListings([]adapter.RomSource{source}, cache, 24*time.Hour, WithClock(func() time.Time { return now }))

	page, err := listings.ObtainPlatformListing(context.Background(), "ps2")
	if err != nil {
		t.Fatalf("ObtainPlatformListing() error = %v", err)
	}
	if len(page.Games()) != 1 || source.calls != 1 {
		t.Fatalf("games = %d, source calls = %d; want the source asked again for 1 game", len(page.Games()), source.calls)
	}
}
