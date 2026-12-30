package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/sqlite"
)

func TestMain(m *testing.M) {
	log.Logger = zerolog.Nop()
	os.Exit(m.Run())
}

func TestParseFlagsOverridesDatabaseAndSetsRollback(t *testing.T) {
	base := config.Config{Database: config.DatabaseConfig{Path: "/env/app.db"}}

	cfg, rollback, err := parseFlags([]string{"--database=/flag/app.db", "--rollback"}, base, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, "/flag/app.db", cfg.Database.Path)
	assert.True(t, rollback)
}

func TestParseFlagsRejectsUnknownFlag(t *testing.T) {
	_, _, err := parseFlags([]string{"--unknown"}, config.Config{}, io.Discard)

	assert.Error(t, err)
}

func TestRunMigratesAndRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	cfg := config.Config{Database: config.DatabaseConfig{Path: path}}

	ready, err := sqlite.SchemaReady(t.Context(), path)
	require.NoError(t, err)
	assert.False(t, ready)

	require.NoError(t, run(t.Context(), cfg, false))
	ready, err = sqlite.SchemaReady(t.Context(), path)
	require.NoError(t, err)
	assert.True(t, ready)

	require.NoError(t, run(t.Context(), cfg, true))
	ready, err = sqlite.SchemaReady(t.Context(), path)
	require.NoError(t, err)
	assert.False(t, ready)
}
