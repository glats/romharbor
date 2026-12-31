package query

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/install"
)

type ObtainJob struct {
	ID string
}

type ObtainJobHandler decorator.QueryHandler[ObtainJob, install.Job]

type obtainJobQuery struct {
	jobs adapter.RomJobStore
}

func NewObtainJobHandler(jobs adapter.RomJobStore, metric decorator.MetricsClient) ObtainJobHandler {
	return decorator.ApplyQueryDecorators[ObtainJob, install.Job](obtainJobQuery{jobs: jobs}, metric)
}

func (q obtainJobQuery) Handle(ctx context.Context, query ObtainJob) (install.Job, error) {
	job, ok, err := q.jobs.Get(ctx, query.ID)
	if err != nil {
		return install.Job{}, err
	}
	if !ok {
		return install.Job{}, install.ErrJobNotFound
	}
	return job, nil
}
