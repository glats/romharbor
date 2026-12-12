package web_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romcache"
	"app.ddd/internal/adapter/romlibrary"
	"app.ddd/internal/adapter/romlistings"
	appmock "app.ddd/internal/app/mock"
	"app.ddd/internal/domain/rom"
	"app.ddd/internal/port/web"
	"app.ddd/internal/service"
)

type partialSource struct {
	name  string
	games []rom.Game
	err   error
}

func (s partialSource) Name() string        { return s.name }
func (s partialSource) Platforms() []string { return nil }

func (s partialSource) Search(context.Context, rom.Query) ([]rom.Game, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.games, nil
}

func newPartialCatalogHandler(t *testing.T, sources ...adapter.RomSource) http.Handler {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	jobs := newJobs(t)
	listings := romlistings.NewListings(sources, romcache.New(t.TempDir()), time.Hour)
	library := &romlibrary.Library{Root: t.TempDir()}
	downloads := newDownloads(t, library, jobs, quiet)
	application := service.NewApp(appmock.NewUserRepository(t), listings, downloads, jobs)
	t.Cleanup(func() { _ = downloads.Shutdown(context.Background()) })
	return web.NewHandler(application, web.WithLogger(quiet))
}

func answeredGame() partialSource {
	return partialSource{name: "healthy", games: []rom.Game{{ID: "fixture:1", Platform: "snes", Title: "Answered"}}}
}

func brokenSource() partialSource {
	return partialSource{name: "broken", err: errors.New("upstream unavailable")}
}

func TestCatalogShowsTheNoticeAndTheGamesOfTheSourcesThatAnswered(t *testing.T) {
	handler := newPartialCatalogHandler(t, brokenSource(), answeredGame())

	rec := do(t, handler, http.MethodGet, "/platform/snes")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Some sources did not respond: broken. Showing results from the others.")
	assert.Contains(t, rec.Body.String(), "Answered")
}

func TestCatalogAPIGamesNamesTheFailedSources(t *testing.T) {
	handler := newPartialCatalogHandler(t, brokenSource(), answeredGame())

	rec := do(t, handler, http.MethodGet, "/api/games?platform=snes")

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeJSON(t, rec)
	require.Len(t, body["games"], 1)
	assert.Equal(t, []any{"broken"}, body["failedSources"])
}

func TestCatalogAPIGamesOmitsTheFailedSourcesWhenEverySourceAnswers(t *testing.T) {
	handler := newPartialCatalogHandler(t, answeredGame())

	rec := do(t, handler, http.MethodGet, "/api/games?platform=snes")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	body := decodeJSON(t, rec)
	require.Len(t, body, 1)
	require.Len(t, body["games"], 1)
	assert.NotContains(t, body, "failedSources")
}

type platformGamesSource struct {
	name  string
	slug  string
	count int
}

func (s platformGamesSource) Name() string        { return s.name }
func (s platformGamesSource) Platforms() []string { return nil }

func (s platformGamesSource) Search(_ context.Context, q rom.Query) ([]rom.Game, error) {
	if q.Platform != s.slug {
		return nil, nil
	}
	games := make([]rom.Game, 0, s.count)
	for i := range s.count {
		games = append(games, rom.Game{
			ID:       fmt.Sprintf("%s:%d", s.name, i),
			Source:   s.name,
			Platform: s.slug,
			Title:    fmt.Sprintf("Mario Land %03d", i),
		})
	}
	return games, nil
}

func TestGlobalSearchLinksToTheFullResultsOfAGroupBeyondTheLimit(t *testing.T) {
	handler := newPartialCatalogHandler(t, platformGamesSource{name: "bulk", slug: "snes", count: 30})

	rec := do(t, handler, http.MethodGet, "/search?q=mario")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "See all 30 results in Super Nintendo Entertainment System")
	assert.Contains(t, rec.Body.String(), `href="/platform/snes?q=mario"`)
}

func TestPlatformPageShowsTheRangeAndTheTotalOfTheResults(t *testing.T) {
	handler := newPartialCatalogHandler(t, platformGamesSource{name: "bulk", slug: "snes", count: 120})

	rec := do(t, handler, http.MethodGet, "/platform/snes?limit=50")
	last := do(t, handler, http.MethodGet, "/platform/snes?limit=50&offset=100")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Showing 1–50 of 120")
	assert.Contains(t, rec.Body.String(), `rel="next"`)
	assert.Contains(t, last.Body.String(), "Showing 101–120 of 120")
	assert.NotContains(t, last.Body.String(), `rel="next"`)
}

func TestSearchWithoutResultsNamesTheSourcesThatDidNotRespond(t *testing.T) {
	handler := newPartialCatalogHandler(t, brokenSource(), answeredGame())

	rec := do(t, handler, http.MethodGet, "/search?q=zzzz")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "No results because these sources did not respond: broken.")
	assert.Contains(t, rec.Body.String(), `href="/search?q=zzzz"`)
	assert.NotContains(t, rec.Body.String(), "No games matched.")
}

func TestGameDetailNamesTheMirrorsOfTheGame(t *testing.T) {
	game := rom.Game{ID: "fixture:1", Source: "archive.org", Mirrors: []string{"lolroms"}, Platform: "snes", Title: "Answered"}
	handler := newPartialCatalogHandler(t, partialSource{name: "archive.org", games: []rom.Game{game}})

	do(t, handler, http.MethodGet, "/platform/snes")

	rec := do(t, handler, http.MethodGet, "/game/"+encodeGameID(game.ID))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "source: archive.org (also on lolroms)")
}

func TestCatalogPageCarriesTheNavigationLoader(t *testing.T) {
	handler := newPartialCatalogHandler(t, answeredGame())

	home := do(t, handler, http.MethodGet, "/")
	platform := do(t, handler, http.MethodGet, "/platform/snes")

	require.Equal(t, http.StatusOK, home.Code)
	assert.Contains(t, home.Body.String(), `id="page-loading"`)
	assert.Contains(t, home.Body.String(), `data-loading="Searching every platform for “%q”…"`)
	assert.Contains(t, platform.Body.String(), `data-loading="Searching Super Nintendo Entertainment System for “%q”…"`)
	assert.Contains(t, platform.Body.String(), `data-loading="Loading Super Nintendo Entertainment System…"`)
}
