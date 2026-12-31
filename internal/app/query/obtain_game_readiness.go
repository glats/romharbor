package query

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/compatibility"
)

type ObtainGameReadiness struct {
	ID string
}

type ObtainGameReadinessHandler decorator.QueryHandler[ObtainGameReadiness, compatibility.GameReadiness]

type obtainGameReadinessQuery struct {
	jobs      obtainJobQuery
	inspector adapter.RomGameInspector
}

func NewObtainGameReadinessHandler(jobs adapter.RomJobStore, inspector adapter.RomGameInspector, metrics decorator.MetricsClient) ObtainGameReadinessHandler {
	return decorator.ApplyQueryDecorators[ObtainGameReadiness, compatibility.GameReadiness](obtainGameReadinessQuery{
		jobs: obtainJobQuery{jobs: jobs}, inspector: inspector,
	}, metrics)
}

func (q obtainGameReadinessQuery) Handle(ctx context.Context, input ObtainGameReadiness) (compatibility.GameReadiness, error) {
	job, err := q.jobs.Handle(ctx, ObtainJob(input))
	if err != nil {
		return compatibility.GameReadiness{}, err
	}
	report := q.inspector.InspectGame(ctx, job)
	if _, err := q.inspector.PrepareGameBundle(ctx, job); err == nil {
		report = report.WithBundleReady(true)
	}
	if job.IsPlayStation() {
		report = report.WithCompatibility(compatibility.PlayStationCompatibility(report))
	}
	return report, nil
}
