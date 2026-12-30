package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom"
)

func TestListJobsReturnsEveryStoredJob(t *testing.T) {
	jobs := fakeJobs{jobs: []rom.Job{
		rom.NewJob(rom.WithJobID("2"), rom.WithJobStatus(rom.JobDone)),
		rom.NewJob(rom.WithJobID("1"), rom.WithJobStatus(rom.JobQueued)),
	}}

	got, err := NewListJobsHandler(jobs, metric.NoOp{}).Handle(context.Background(), ListJobs{})

	require.NoError(t, err)
	assert.Equal(t, jobs.jobs, got)
}
