package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSourcesDefaultsToArchiveOrgAndRejectsUnknown(t *testing.T) {
	sources, err := buildSources("archive.org")
	require.NoError(t, err)
	require.Len(t, sources, 1)
	assert.Equal(t, "archive.org", sources[0].Name())

	_, err = buildSources("archive.org,unknown")
	assert.EqualError(t, err, "unknown source: unknown")

	assert.EqualError(t, ValidateSources(""), "no ROM sources enabled")
}
