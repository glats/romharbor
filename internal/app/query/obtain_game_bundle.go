package query

import (
	"context"
	"io"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
)

type ObtainGameBundle struct {
	ID string
}

type GameBundle struct {
	Name     string
	WriteZIP func(context.Context, io.Writer) error
}

type ObtainGameBundleHandler decorator.QueryHandler[ObtainGameBundle, GameBundle]

type obtainGameBundleQuery struct {
	jobs      obtainJobQuery
	inspector adapter.RomGameInspector
}

func NewObtainGameBundleHandler(jobs adapter.RomJobStore, inspector adapter.RomGameInspector, metrics decorator.MetricsClient) ObtainGameBundleHandler {
	return decorator.ApplyQueryDecorators[ObtainGameBundle, GameBundle](obtainGameBundleQuery{
		jobs: obtainJobQuery{jobs: jobs}, inspector: inspector,
	}, metrics)
}

func (q obtainGameBundleQuery) Handle(ctx context.Context, input ObtainGameBundle) (GameBundle, error) {
	job, err := q.jobs.Handle(ctx, ObtainJob(input))
	if err != nil {
		return GameBundle{}, err
	}
	bundle, err := q.inspector.PrepareGameBundle(ctx, job)
	if err != nil {
		return GameBundle{}, err
	}
	return GameBundle{
		Name:     bundle.Name(),
		WriteZIP: bundle.WriteZIP,
	}, nil
}
