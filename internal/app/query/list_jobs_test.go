package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/install"
)

func TestListJobsReturnsEveryStoredJob(t *testing.T) {
	jobs := fakeJobs{jobs: []install.Job{
		install.NewJob(install.WithJobID("2"), install.WithJobStatus(install.JobDone)),
		install.NewJob(install.WithJobID("1"), install.WithJobStatus(install.JobQueued)),
	}}

	got, err := NewListJobsHandler(jobs, metric.NoOp{}).Handle(context.Background(), ListJobs{})

	require.NoError(t, err)
	assert.Equal(t, jobs.jobs, got)
}
