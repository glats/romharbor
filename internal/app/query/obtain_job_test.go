package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/install"
)

func TestObtainJobReadsTheStoredJob(t *testing.T) {
	stored := install.NewJob(install.WithJobID("1"), install.WithJobStatus(install.JobDone), install.WithJobTotal(10), install.WithJobDownloaded(10), install.WithJobPath("/library/Game.sfc"))
	handler := NewObtainJobHandler(fakeJobs{jobs: []install.Job{stored}}, metric.NoOp{})
	ctx := context.Background()

	got, err := handler.Handle(ctx, ObtainJob{ID: "1"})
	require.NoError(t, err)
	assert.Equal(t, stored, got)

	_, err = handler.Handle(ctx, ObtainJob{ID: "missing"})
	assert.ErrorIs(t, err, install.ErrJobNotFound)
}
