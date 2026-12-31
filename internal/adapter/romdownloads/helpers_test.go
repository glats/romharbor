package romdownloads

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

type fakeLibrary struct {
	mu       sync.Mutex
	installs []string
	install  func(ctx context.Context, req install.InstallRequest, progress func(int64, int64)) (install.InstallResult, error)
}

func (f *fakeLibrary) Install(ctx context.Context, req install.InstallRequest, progress func(int64, int64)) (install.InstallResult, error) {
	f.mu.Lock()
	f.installs = append(f.installs, req.Game().ID())
	f.mu.Unlock()
	return f.install(ctx, req, progress)
}

func (f *fakeLibrary) installed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.installs...)
}

func succeeds(ctx context.Context, req install.InstallRequest, _ func(int64, int64)) (install.InstallResult, error) {
	return install.NewInstallResult("/library/"+req.File().Name(), req.File().Size(), false, false), nil
}

func blocksUntilCancelled(started chan<- struct{}) func(context.Context, install.InstallRequest, func(int64, int64)) (install.InstallResult, error) {
	return func(ctx context.Context, _ install.InstallRequest, _ func(int64, int64)) (install.InstallResult, error) {
		started <- struct{}{}
		<-ctx.Done()
		return install.InstallResult{}, ctx.Err()
	}
}

func openStore(t *testing.T) (*sqlite.JobStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return sqlite.NewJobStore(db), path
}

func storePorts(store *sqlite.JobStore) JobPorts {
	return JobPorts{Worker: store, Maintenance: store}
}

func newTestRunner(t *testing.T, library *fakeLibrary, jobs JobPorts, options ...Option) *Runner {
	t.Helper()
	policy := DefaultPolicy()
	policy.Poll = 10 * time.Millisecond
	policy.ProgressEvery = 10 * time.Millisecond
	policy.Backoff = func(int) time.Duration { return 20 * time.Millisecond }
	runner := NewRunner(library, jobs, policy, options...)
	t.Cleanup(func() { _ = runner.Shutdown(context.Background()) })
	return runner
}

func gameRequest(id string) install.InstallRequest {
	file := catalog.NewFile(catalog.WithFileName(id+".sfc"), catalog.WithFileSize(100), catalog.WithFileURL("http://unused.invalid/"+id))
	game := catalog.NewGame(catalog.WithGameID(id), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Title "+id), catalog.WithGameFiles([]catalog.File{file}))
	platform, _ := catalog.PlatformBySlug("snes")
	return install.NewInstallRequest(game, file, platform)
}

func waitForJob(t *testing.T, store *sqlite.JobStore, id string, ok func(install.Job) bool) install.Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		job, found, err := store.Get(context.Background(), id)
		require.NoError(t, err)
		if found && ok(job) {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s never reached the expected state, last = %+v", id, job)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func status(want install.JobStatus) func(install.Job) bool {
	return func(j install.Job) bool { return j.Status() == want }
}
