package command

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

type fixtureSource struct {
	games      []catalog.Game
	searchOnly bool
}

func (f fixtureSource) SearchOnly() bool { return f.searchOnly }

func (f fixtureSource) ResolveGame(id string) (catalog.Game, bool) {
	if !f.searchOnly {
		return catalog.Game{}, false
	}
	for _, g := range f.games {
		if g.ID() == id {
			return g, true
		}
	}
	return catalog.Game{}, false
}

func (f fixtureSource) Name() string { return "fixture" }
func (f fixtureSource) Platforms() []string {
	seen := map[string]bool{}
	var slugs []string
	for _, g := range f.games {
		if !seen[g.Platform()] {
			seen[g.Platform()] = true
			slugs = append(slugs, g.Platform())
		}
	}
	return slugs
}

func (f fixtureSource) Search(_ context.Context, _ catalog.Query) ([]catalog.Game, error) {
	return f.games, nil
}

func (f fixtureSource) ResolvePlatform(_ context.Context, id string) (string, bool, error) {
	for _, g := range f.games {
		if g.ID() == id {
			return g.Platform(), true, nil
		}
	}
	return "", false, nil
}

type noCache struct{}

func (noCache) Load(string) (catalog.Listing, error) { return catalog.Listing{}, context.Canceled }
func (noCache) Store(string, catalog.Listing) error  { return nil }

type blockingLibrary struct {
	started chan struct{}
}

func (b *blockingLibrary) Install(ctx context.Context, _ install.InstallRequest, _ func(int64, int64)) (install.InstallResult, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return install.InstallResult{}, ctx.Err()
}

type recordingMetrics struct {
	keys []string
}

func (r *recordingMetrics) Inc(key string, _ int) {
	r.keys = append(r.keys, key)
}

type downloadFixture struct {
	listings  *romlistings.Listings
	downloads *romdownloads.Enqueuer
	jobs      *sqlite.JobStore
	library   *blockingLibrary
}

func newDownloadFixture(t *testing.T, games ...catalog.Game) downloadFixture {
	t.Helper()
	return newSourceFixture(t, false, games...)
}

func newSourceFixture(t *testing.T, searchOnly bool, games ...catalog.Game) downloadFixture {
	t.Helper()
	library := &blockingLibrary{started: make(chan struct{}, 1)}
	path := filepath.Join(t.TempDir(), "app.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	jobs := sqlite.NewJobStore(db)
	policy := romdownloads.DefaultPolicy()
	policy.Poll = 5 * time.Millisecond
	downloads := romdownloads.NewEnqueuer(jobs)
	runner := romdownloads.NewRunner(library, romdownloads.JobPorts{
		Worker:      jobs,
		Maintenance: jobs,
	}, policy)
	require.NoError(t, runner.Resume(context.Background()))
	t.Cleanup(func() { _ = runner.Shutdown(context.Background()) })
	return downloadFixture{
		listings:  romlistings.NewListings([]adapter.RomSource{fixtureSource{games: games, searchOnly: searchOnly}}, noCache{}, time.Hour),
		downloads: downloads,
		jobs:      jobs,
		library:   library,
	}
}

func awaitInstall(t *testing.T, library *blockingLibrary) {
	t.Helper()
	select {
	case <-library.started:
	case <-time.After(5 * time.Second):
		t.Fatal("download did not reach the library")
	}
}

func TestStartDownloadRejectsInvalidGamesBeforeQueueingAJob(t *testing.T) {
	snes := catalog.NewGame(catalog.WithGameID("ok"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("OK"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("OK.sfc"), catalog.WithFileURL("http://unused.invalid/ok"))}))
	noFile := catalog.NewGame(catalog.WithGameID("nofile"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("No file"))
	tests := []struct {
		name    string
		gameID  string
		wantErr error
	}{
		{name: "unknown game", gameID: "missing", wantErr: catalog.ErrGameNotFound},
		{name: "game without a file", gameID: "nofile", wantErr: catalog.ErrNoDownloadFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newDownloadFixture(t, snes, noFile)

			err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{
				GameID: tt.gameID,
			})

			require.ErrorIs(t, err, tt.wantErr)
			jobs, listErr := fx.jobs.List(context.Background())
			require.NoError(t, listErr)
			assert.Empty(t, jobs)
		})
	}
}

func TestStartDownloadRejectsGamesOnUnknownPlatforms(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("odd"), catalog.WithGamePlatform("nope"), catalog.WithGameTitle("Nope Game"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Nope.bin"), catalog.WithFileURL("http://unused.invalid/nope"))}))
	fx := newDownloadFixture(t, game)
	_, err := fx.listings.SearchSources(context.Background(), "nope", "")
	require.NoError(t, err)

	err = NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{
		GameID: "odd",
	})

	require.ErrorIs(t, err, catalog.ErrUnknownPlatform)
	jobs, listErr := fx.jobs.List(context.Background())
	require.NoError(t, listErr)
	assert.Empty(t, jobs)
}

func TestStartDownloadQueuesAValidGame(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("g"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("G"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("G.sfc"), catalog.WithFileSize(7), catalog.WithFileURL("http://unused.invalid/g"))}))
	fx := newDownloadFixture(t, game)

	err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{
		GameID: "g",
	})

	require.NoError(t, err)
	jobs, listErr := fx.jobs.List(context.Background())
	require.NoError(t, listErr)
	require.Len(t, jobs, 1)
	job := jobs[0]
	assert.Equal(t, "1", job.ID())
	assert.Equal(t, "g", job.GameID())
	assert.Equal(t, "G", job.Title())
	assert.Equal(t, int64(7), job.Total())
	awaitInstall(t, fx.library)
}

func TestStartDownloadPersistsTheQueuedJobInTheStore(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("g"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("G"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("G.sfc"), catalog.WithFileSize(7), catalog.WithFileURL("http://unused.invalid/g"))}))
	fx := newDownloadFixture(t, game)

	err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{
		GameID: "g",
	})

	require.NoError(t, err)
	stored, ok, err := fx.jobs.Get(context.Background(), "1")
	require.NoError(t, err)
	require.True(t, ok, "the queued job is not in the store")
	assert.Equal(t, "g", stored.GameID())
	assert.Equal(t, "G", stored.Title())
	assert.Equal(t, int64(7), stored.Total())
	awaitInstall(t, fx.library)
}

func TestStartDownloadRejectsNewDownloadsAfterShutdownWithoutQueueingAJob(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("g"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("G"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("G.sfc"), catalog.WithFileURL("http://unused.invalid/g"))}))
	fx := newDownloadFixture(t, game)
	require.NoError(t, fx.downloads.Shutdown(context.Background()))

	err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{
		GameID: "g",
	})

	require.ErrorIs(t, err, catalog.ErrShuttingDown)
	jobs, listErr := fx.jobs.List(context.Background())
	require.NoError(t, listErr)
	assert.Empty(t, jobs)
}

type failingListings struct {
	err error
}

func (f failingListings) PlatformCounts(context.Context) ([]catalog.PlatformCount, error) {
	return nil, f.err
}

func (f failingListings) ObtainPlatformListing(context.Context, string) (catalog.GamePage, error) {
	return catalog.GamePage{}, f.err
}

func (f failingListings) SearchSources(context.Context, string, string) (catalog.GamePage, error) {
	return catalog.GamePage{}, f.err
}

func (f failingListings) Game(context.Context, string) (catalog.Game, bool, error) {
	return catalog.Game{}, false, f.err
}

type failingDownloads struct {
	err error
}

func (f failingDownloads) Start(context.Context, install.InstallRequest) (install.Job, error) {
	return install.Job{}, f.err
}

func TestStartDownloadReportsListingFailuresInsteadOfGameNotFound(t *testing.T) {
	cause := errors.New("source unavailable")
	handler := NewStartDownloadHandler(failingListings{err: cause}, failingDownloads{err: errors.New("downloads not reached")}, metric.NoOp{})

	err := handler.Handle(context.Background(), StartDownload{GameID: "g"})

	require.ErrorIs(t, err, cause)
	assert.NotErrorIs(t, err, catalog.ErrGameNotFound)
}

func TestStartDownloadReportsDecoratorMetrics(t *testing.T) {
	game := catalog.NewGame(catalog.WithGameID("g"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("G"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("G.sfc"), catalog.WithFileURL("http://unused.invalid/g"))}))
	fx := newDownloadFixture(t, game)
	metrics := &recordingMetrics{}
	handler := NewStartDownloadHandler(fx.listings, fx.downloads, metrics)

	err := handler.Handle(context.Background(), StartDownload{GameID: "missing"})
	require.ErrorIs(t, err, catalog.ErrGameNotFound)
	err = handler.Handle(context.Background(), StartDownload{GameID: "g"})
	require.NoError(t, err)

	assert.Contains(t, metrics.keys, "commands.startdownload.failure")
	assert.Contains(t, metrics.keys, "commands.startdownload.success")
	awaitInstall(t, fx.library)
}

func discGame(id, title string) catalog.Game {
	return catalog.NewGame(catalog.WithGameID(id), catalog.WithGameSource("fixture"), catalog.WithGamePlatform("psx"), catalog.WithGameTitle(title), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName(title+".7z"), catalog.WithFileURL("http://unused.invalid/"+id), catalog.WithFileArchive(true))}))
}

func TestStartDownloadOfOneDiscAlsoQueuesTheOtherDiscsOfTheSameRelease(t *testing.T) {
	for name, searchOnly := range map[string]bool{"a search source": true, "a listing source": false} {
		t.Run(name, func(t *testing.T) {
			assertSiblingDiscsQueued(t, searchOnly)
		})
	}
}

func assertSiblingDiscsQueued(t *testing.T, searchOnly bool) {
	t.Helper()
	fx := newSourceFixture(t, searchOnly,
		discGame("d1", "Driver 2 (USA) (Disc 1)"),
		discGame("d2", "Driver 2 (USA) (Disc 2)"),
		discGame("d1r", "Driver 2 (USA) (Disc 1) (Rev 1)"),
		discGame("eu", "Driver 2 - Back on the Streets (Europe) (Disc 2)"),
		discGame("demo", "Driver 2 (USA) (Demo)"),
	)

	err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{GameID: "d1"})

	require.NoError(t, err)
	assert.Eventually(t, func() bool {
		jobs, listErr := fx.jobs.List(context.Background())
		return listErr == nil && len(jobs) == 2
	}, 5*time.Second, 10*time.Millisecond)
	jobs, err := fx.jobs.List(context.Background())
	require.NoError(t, err)
	ids := []string{}
	for _, queued := range jobs {
		ids = append(ids, queued.GameID())
	}
	assert.ElementsMatch(t, []string{"d1", "d2"}, ids)
}

func TestStartDownloadOfASingleDiscGameQueuesNothingElse(t *testing.T) {
	fx := newDownloadFixture(t,
		discGame("gt", "Gran Turismo (USA)"),
		discGame("gt2", "Gran Turismo 2 (USA) (Disc 1)"),
	)

	err := NewStartDownloadHandler(fx.listings, fx.downloads, metric.NoOp{}).Handle(context.Background(), StartDownload{GameID: "gt"})

	require.NoError(t, err)
	time.Sleep(100 * time.Millisecond)
	jobs, err := fx.jobs.List(context.Background())
	require.NoError(t, err)
	assert.Len(t, jobs, 1)
}
