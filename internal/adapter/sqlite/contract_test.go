package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

func installReq(id, title string) install.InstallRequest {
	platform, _ := catalog.PlatformBySlug("snes")
	return install.NewInstallRequest(
		catalog.NewGame(catalog.WithGameID(id), catalog.WithGamePlatform("snes"), catalog.WithGameTitle(title)),
		catalog.NewFile(catalog.WithFileName("game.sfc"), catalog.WithFileSize(100), catalog.WithFileURL("https://example.com/game.sfc")),
		platform,
	)
}

func TestHostileDataRoundTripsUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hostile.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	store := sqlite.NewJobStore(db)
	ctx := context.Background()

	titles := []string{"'; DROP TABLE jobs;--", `"quoted" 'quoted'`, "日本語 😀", strings.Repeat("x", 100*1024)}
	for i, title := range titles {
		id := "id" + string(rune('a'+i))
		queued, err := store.Enqueue(ctx, installReq(id, title))
		require.NoError(t, err)

		got, found, err := store.Get(ctx, queued.ID())
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, title, got.Title())
	}
}

func TestRollbackThenMigrateRestoresTheSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollback.db")
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	require.NoError(t, sqlite.Rollback(t.Context(), path))
	require.NoError(t, sqlite.Migrate(t.Context(), path))
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = sqlite.NewJobStore(db).List(context.Background())

	assert.NoError(t, err)
}

func TestMigrateAndOpenUseTheSameFileForPathsWithSpacesAndUnicode(t *testing.T) {
	for _, name := range []string{"with space.db", "ü.db", "日本語.db"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			require.NoError(t, sqlite.Migrate(t.Context(), path))
			db, err := sqlite.Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			store := sqlite.NewJobStore(db)
			_, err = store.Enqueue(context.Background(), installReq("g1", "Super Mario World"))
			require.NoError(t, err)

			_, err = store.List(context.Background())

			assert.NoError(t, err)
			assert.FileExists(t, path)
		})
	}
}

func TestPathsThatTheDriversReadDifferentlyAreRejected(t *testing.T) {
	for _, name := range []string{"h#x.db", "q?x.db", "p%20x.db"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, name)

			assert.ErrorContains(t, sqlite.Migrate(t.Context(), path), "must not contain")
			_, err := sqlite.Open(t.Context(), path)
			assert.ErrorContains(t, err, "must not contain")
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr)
			assert.Empty(t, entries, "nothing may be created for a rejected path")
		})
	}
}
