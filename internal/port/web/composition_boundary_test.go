package web_test

import (
	"context"
	"crypto/sha256"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/romcache"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
	"app.ddd/internal/domain/rom"
	"app.ddd/internal/port/web"
	"app.ddd/internal/service"
)

func TestCompositionReusesConfiguredCollaborators(t *testing.T) {
	ctx := context.Background()
	cache := romcache.New(t.TempDir())
	game := rom.NewGame(
		rom.WithGameID("warm"),
		rom.WithGamePlatform("snes"),
		rom.WithGameTitle("Warm"),
		rom.WithGameFiles([]rom.File{rom.NewFile(rom.WithFileName("Warm.sfc"))}),
	)
	require.NoError(t, cache.Store("snes", rom.NewListing(time.Now(), []rom.Game{game})))
	listings := romlistings.NewListings(nil, cache, time.Hour)
	_, err := listings.ObtainPlatformListing(ctx, "snes")
	require.NoError(t, err)
	require.NoError(t, cache.Store("snes", rom.NewListing(time.Now(), nil)))
	jobs := newJobs(t)
	downloads := newDownloads(t, nil, jobs, nil)
	require.NoError(t, downloads.Shutdown(ctx))
	application := service.NewApp(listings, downloads, jobs)
	games, err := application.Query.BrowsePlatformGames.Handle(ctx, query.BrowsePlatformGames{
		Platform: "snes", Limit: 1,
	})
	require.NoError(t, err)
	require.Equal(t, []rom.Game{game}, games.Page.Items)
	require.Empty(t, games.FailedSources)
	err = application.Command.StartDownload.Handle(ctx, command.StartDownload{
		GameID: "warm",
	})
	require.ErrorIs(t, err, rom.ErrShuttingDown)
	require.Empty(t, listJobs(t, jobs))
}

func TestSharedCompositionServesCachedCatalog(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	cache := romcache.New(root)
	require.NoError(t, cache.Store("snes", rom.NewListing(
		time.Now(),
		[]rom.Game{rom.NewGame(rom.WithGameID("fixture:one"), rom.WithGamePlatform("snes"), rom.WithGameTitle("Fixture"))},
	)))
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	jobs := newJobs(t)
	listings := romlistings.NewListings(nil, cache, time.Hour)
	downloads := newDownloads(t, nil, jobs, quiet)
	application := service.NewApp(listings, downloads, jobs)
	t.Cleanup(func() { require.NoError(t, downloads.Shutdown(ctx)) })
	handler := web.NewHandler(application)
	for _, path := range []string{
		"/", "/api/jobs", "/api/games?platform=snes",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, response.Code, path)
		if path == "/api/games?platform=snes" {
			require.Contains(t, response.Body.String(), `"id":"fixture:one"`)
		}
	}
	file := filepath.Join(root, "snes.json")
	before, err := os.ReadFile(file)
	require.NoError(t, err)
	for _, platform := range []string{"unknown", "..%2Fneighbor"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/games?platform="+platform, nil))
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.Equal(t, "{\"error\":\"unknown platform\"}\n", response.Body.String())
		after, err := os.ReadFile(file)
		require.NoError(t, err)
		require.Equal(t, sha256.Sum256(before), sha256.Sum256(after))
	}
}
