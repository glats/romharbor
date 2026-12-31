package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

var romBytes = []byte("romharbor worker test rom")

func romServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(romBytes)
	}))
	t.Cleanup(server.Close)

	return server
}

func installRequest(url string) install.InstallRequest {
	file := catalog.NewFile(catalog.WithFileName("Game.sfc"), catalog.WithFileSize(int64(len(romBytes))), catalog.WithFileURL(url))
	game := catalog.NewGame(catalog.WithGameID("g"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Game"), catalog.WithGameFiles([]catalog.File{file}))
	platform, _ := catalog.PlatformBySlug("snes")
	return install.NewInstallRequest(game, file, platform)
}

func workerConfig(t *testing.T) config.Config {
	t.Helper()

	return config.Config{
		Database: config.DatabaseConfig{Path: filepath.Join(t.TempDir(), "app.db")},
		ROM:      config.ROMConfig{Library: filepath.Join(t.TempDir(), "roms")},
		Jobs:     config.JobsConfig{MaxAttempts: 3, RetryDelay: time.Millisecond, Retention: time.Hour, Timeout: time.Minute},
	}
}

func startWorker(t *testing.T, cfg config.Config) func() error {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg) }()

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
			t.Fatal("the worker did not stop")
			return nil
		}
	}
	t.Cleanup(func() { _ = stop() })

	return stop
}

func waitForJob(t *testing.T, store *sqlite.JobStore, id string) install.Job {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)
	for {
		job, found, err := store.Get(context.Background(), id)
		require.NoError(t, err)
		if found && job.Status() == install.JobDone {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("the job %s was never completed, last = %+v", id, job)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTheWorkerClaimsAndCompletesAQueuedJob(t *testing.T) {
	server := romServer(t)
	cfg := workerConfig(t)
	require.NoError(t, sqlite.Migrate(t.Context(), cfg.Database.Path))
	db, err := sqlite.Open(t.Context(), cfg.Database.Path)
	require.NoError(t, err)
	jobs := sqlite.NewJobStore(db)
	queued, err := jobs.Enqueue(t.Context(), installRequest(server.URL+"/Game.sfc"))
	require.NoError(t, err)

	stop := startWorker(t, cfg)

	done := waitForJob(t, jobs, queued.ID())
	assert.Equal(t, "snes/Game.sfc", done.Path())
	installed, err := os.ReadFile(filepath.Join(cfg.ROM.Library, filepath.FromSlash(done.Path())))
	require.NoError(t, err)
	assert.Equal(t, romBytes, installed)

	require.NoError(t, stop(), "the worker stops gracefully")
}

func TestTheWorkerShutsDownGracefullyWhenTheContextIsCancelled(t *testing.T) {
	cfg := workerConfig(t)
	require.NoError(t, sqlite.Migrate(t.Context(), cfg.Database.Path))
	stop := startWorker(t, cfg)

	require.NoError(t, stop())
}

func TestTheWorkerFailsWhenDatabaseIsNotMigrated(t *testing.T) {
	cfg := workerConfig(t)

	err := run(context.Background(), cfg)

	assert.ErrorContains(t, err, "run cmd/migrate first")
}

func TestTheWebAndTheWorkerShareTheDatabase(t *testing.T) {
	server := romServer(t)
	cfg := workerConfig(t)
	require.NoError(t, sqlite.Migrate(t.Context(), cfg.Database.Path))

	web, err := sqlite.Open(t.Context(), cfg.Database.Path)
	require.NoError(t, err)
	defer func() { _ = web.Close() }()
	enqueuer := romdownloads.NewEnqueuer(sqlite.NewJobStore(web))
	queued, err := enqueuer.Start(context.Background(), installRequest(server.URL+"/Game.sfc"))
	require.NoError(t, err)

	stop := startWorker(t, cfg)

	worker, err := sqlite.Open(t.Context(), cfg.Database.Path)
	require.NoError(t, err)
	defer func() { _ = worker.Close() }()
	done := waitForJob(t, sqlite.NewJobStore(worker), queued.ID())
	assert.Equal(t, install.JobDone, done.Status())
	assert.Equal(t, "snes/Game.sfc", done.Path())

	require.NoError(t, stop())
}

func TestParseFlagsOverridesTheEnvironment(t *testing.T) {
	base := config.Config{
		Database: config.DatabaseConfig{Path: "/env/app.db"},
		ROM:      config.ROMConfig{Library: "/env/roms"},
	}

	cfg, err := parseFlags([]string{"--library=/flag/roms", "--database=/flag/app.db"}, base, os.Stderr)

	require.NoError(t, err)
	assert.Equal(t, "/flag/roms", cfg.ROM.Library)
	assert.Equal(t, "/flag/app.db", cfg.Database.Path)
}

func TestParseFlagsKeepsTheEnvironmentWhenUnset(t *testing.T) {
	base := config.Config{
		Database: config.DatabaseConfig{Path: "/env/app.db"},
		ROM:      config.ROMConfig{Library: "/env/roms"},
	}

	cfg, err := parseFlags(nil, base, os.Stderr)

	require.NoError(t, err)
	assert.Equal(t, base, cfg)
}

func TestParseFlagsRejectsAnUnknownFlag(t *testing.T) {
	_, err := parseFlags([]string{"--no-such-flag"}, config.Config{}, os.Stderr)

	assert.Error(t, err)
}
