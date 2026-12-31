package query

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/install"
)

type ListJobs struct{}

type ListJobsHandler decorator.QueryHandler[ListJobs, []install.Job]

type listJobsQuery struct {
	jobs adapter.RomJobStore
}

func NewListJobsHandler(jobs adapter.RomJobStore, metric decorator.MetricsClient) ListJobsHandler {
	return decorator.ApplyQueryDecorators[ListJobs, []install.Job](listJobsQuery{jobs: jobs}, metric)
}

func (q listJobsQuery) Handle(ctx context.Context, _ ListJobs) ([]install.Job, error) {
	return q.jobs.List(ctx)
}
