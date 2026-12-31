package main

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/common/trace"
	"app.ddd/internal/domain/rom"
	"app.ddd/internal/service"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

func TestWithTraceIDAttachesUniqueIDPerRequest(t *testing.T) {
	var ids []string
	handler := withTraceID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ids = append(ids, trace.GetTraceID(r.Context()))
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	require.Len(t, ids, 2)
	assert.NotEmpty(t, ids[0])
	assert.NotEmpty(t, ids[1])
	assert.NotEqual(t, ids[0], ids[1])
}

func TestCatalogServerLeavesResponsesUncapped(t *testing.T) {
	application := service.NewApp(nil, nil, nil)
	server := newHTTPServer(application)

	assert.Zero(t, server.WriteTimeout)
	assert.Equal(t, 10*time.Second, server.ReadHeaderTimeout)
}

func TestParseFlagsOverridesEnvironment(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9000")
	t.Setenv("ROM_LIBRARY_PATH", "/env/library")
	t.Setenv("ROM_SOURCES", "lolroms")
	t.Setenv("ROM_CACHE_TTL", "1h")
	base, err := config.Parse()
	require.NoError(t, err)

	cfg, err := parseFlags([]string{
		"--listen=127.0.0.1:8082", "--library=/flag/library", "--cache=/flag/cache",
		"--sources=archive.org", "--ttl=5m",
	}, base, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:8082", cfg.HTTP.Addr)
	assert.Equal(t, "/flag/library", cfg.ROM.Library)
	assert.Equal(t, "/flag/cache", cfg.ROM.Cache)
	assert.Equal(t, "archive.org", cfg.ROM.Sources)
	assert.Equal(t, 5*time.Minute, cfg.ROM.CacheTTL)
}

func TestParseFlagsKeepsEnvironmentWhenUnset(t *testing.T) {
	t.Setenv("ROM_LIBRARY_PATH", "/env/library")
	t.Setenv("ROM_SOURCES", "dlarchive")
	base, err := config.Parse()
	require.NoError(t, err)

	cfg, err := parseFlags(nil, base, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, "/env/library", cfg.ROM.Library)
	assert.Equal(t, "dlarchive", cfg.ROM.Sources)
	assert.Equal(t, base, cfg)
}

func TestBuildSourcesDefaultsToArchiveOrgAndRejectsUnknown(t *testing.T) {
	sources, err := buildSources("archive.org")
	require.NoError(t, err)
	require.Len(t, sources, 1)
	assert.Equal(t, "archive.org", sources[0].Name())

	_, err = buildSources("archive.org,unknown")
	assert.EqualError(t, err, "unknown source: unknown")
}

func TestParseFlagsRejectsUnknownFlag(t *testing.T) {
	_, err := parseFlags([]string{"--no-such-flag"}, config.Config{}, io.Discard)

	assert.Error(t, err)
}

type runningServer struct {
	baseURL string
	stop    func() error
}

func start(t *testing.T, databasePath string) runningServer {
	t.Helper()

	cfg := config.Config{
		HTTP:     config.HTTPConfig{Addr: "127.0.0.1:0"},
		Database: config.DatabaseConfig{Path: databasePath},
		ROM:      config.ROMConfig{Sources: "archive.org", Cache: filepath.Join(t.TempDir(), "cache"), Library: filepath.Join(t.TempDir(), "roms")},
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, func(addr net.Addr) { ready <- addr }) }()

	var addr net.Addr
	select {
	case addr = <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("server stopped before listening: %v", err)
	case <-time.After(30 * time.Second):
		cancel()
		t.Fatal("server did not start")
	}

	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(30 * time.Second):
			t.Fatal("server did not stop")
			return nil
		}
	}
	t.Cleanup(func() { _ = stop() })

	return runningServer{baseURL: "http://" + addr.String(), stop: stop}
}

func TestRunFailsWhenDatabaseIsNotMigrated(t *testing.T) {
	cfg := config.Config{
		HTTP:     config.HTTPConfig{Addr: "127.0.0.1:0"},
		Database: config.DatabaseConfig{Path: filepath.Join(t.TempDir(), "app.db")},
	}

	err := run(context.Background(), cfg, nil)

	assert.ErrorContains(t, err, "run cmd/migrate first")
}

func TestTheWebServerServesCatalogAndStaticAssetsOverHTTP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))

	server := start(t, path)

	for _, target := range []string{"/", "/api/jobs", "/static/catalog.js"} {
		res, err := http.Get(server.baseURL + target)
		require.NoError(t, err, target)
		body, readErr := io.ReadAll(res.Body)
		_ = res.Body.Close()
		require.NoError(t, readErr, target)
		assert.Equal(t, http.StatusOK, res.StatusCode, target)
		assert.NotEmpty(t, body, target)
	}
	require.NoError(t, server.stop())
}

func TestTheWebServerQueuesTheDownloadsWithoutRunningThem(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(upstream.Close)

	path := filepath.Join(t.TempDir(), "app.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	jobs := sqlite.NewJobStore(db)
	job, err := jobs.Enqueue(t.Context(), rom.NewInstallRequest(
		rom.NewGame(rom.WithGameID("a"), rom.WithGamePlatform("snes"), rom.WithGameTitle("A")),
		rom.NewFile(rom.WithFileName("a.sfc"), rom.WithFileSize(100), rom.WithFileURL(upstream.URL+"/a.sfc")),
		rom.Platform{},
	))
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_ = start(t, path)
	time.Sleep(300 * time.Millisecond)

	raw, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	defer func() { _ = raw.Close() }()
	var status string
	var attempts int
	require.NoError(t, raw.QueryRow(`SELECT status, attempts FROM jobs WHERE id = ?`, job.ID()).Scan(&status, &attempts))
	assert.Equal(t, rom.JobQueued.String(), status, "the web server does not run the downloads")
	assert.Zero(t, attempts, "the web server does not claim the downloads")
}

func TestRunFailsWhenTheDatabaseCannotBePrepared(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	cfg := config.Config{
		HTTP:     config.HTTPConfig{Addr: "127.0.0.1:0"},
		Database: config.DatabaseConfig{Path: filepath.Join(blocker, "app.db")},
	}

	err := run(context.Background(), cfg, nil)

	assert.Error(t, err)
}

func TestRunFailsWhenTheAddressIsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	cfg := config.Config{
		HTTP:     config.HTTPConfig{Addr: "not-an-address"},
		Database: config.DatabaseConfig{Path: path},
		ROM:      config.ROMConfig{Sources: "archive.org"},
	}

	err := run(context.Background(), cfg, nil)

	assert.Error(t, err)
}
