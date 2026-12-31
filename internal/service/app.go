package service

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/app"
	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

type unconfiguredCovers struct{}

func (unconfiguredCovers) Cover(context.Context, string, string) (catalog.Cover, error) {
	return catalog.Cover{}, catalog.ErrCoverNotFound
}

type unconfiguredGameInspector struct{}

func (unconfiguredGameInspector) InspectGame(context.Context, install.Job) compatibility.GameReadiness {
	return compatibility.NewGameReadiness(
		compatibility.WithReadinessStatus(compatibility.ReadinessUnknown),
		compatibility.WithReadinessReason("Game inspector is not configured."),
	)
}

func (unconfiguredGameInspector) PrepareGameBundle(context.Context, install.Job) (adapter.RomGameBundle, error) {
	return nil, install.ErrBundleUnavailable
}

type Option func(*app.Application, adapter.RomJobStore, decorator.MetricsClient)

func WithGameInspector(inspector adapter.RomGameInspector) Option {
	return func(application *app.Application, jobs adapter.RomJobStore, metrics decorator.MetricsClient) {
		if inspector == nil {
			return
		}
		application.Query.ObtainGameReadiness = query.NewObtainGameReadinessHandler(jobs, inspector, metrics)
		application.Query.ObtainGameBundle = query.NewObtainGameBundleHandler(jobs, inspector, metrics)
	}
}

func WithCovers(covers adapter.RomCovers) Option {
	return func(application *app.Application, _ adapter.RomJobStore, metrics decorator.MetricsClient) {
		if covers == nil {
			return
		}
		application.Query.ObtainCover = query.NewObtainCoverHandler(covers, metrics)
	}
}

func NewApp(listings adapter.RomListings, downloads adapter.RomDownloads, jobs adapter.RomJobStore, options ...Option) *app.Application {
	metrics := metric.NoOp{}
	defaultInspector := unconfiguredGameInspector{}

	application := &app.Application{
		Command: &app.Command{
			StartDownload: command.NewStartDownloadHandler(listings, downloads, metrics),
		},
		Query: &app.Query{
			ListPlatforms:         query.NewListPlatformsHandler(listings, metrics),
			ListCatalogPlatforms:  query.NewListCatalogPlatformsHandler(metrics),
			ObtainPlatform:        query.NewObtainPlatformHandler(metrics),
			EvaluateCompatibility: query.NewEvaluateCompatibilityHandler(metrics),
			BrowsePlatformGames:   query.NewBrowsePlatformGamesHandler(listings, metrics),
			SearchGames:           query.NewSearchGamesHandler(listings, metrics),
			SearchAllGames:        query.NewSearchAllGamesHandler(listings, metrics),
			ObtainGame:            query.NewObtainGameHandler(listings, metrics),
			ListJobs:              query.NewListJobsHandler(jobs, metrics),
			ObtainJob:             query.NewObtainJobHandler(jobs, metrics),
			ObtainCover:           query.NewObtainCoverHandler(unconfiguredCovers{}, metrics),
			ObtainGameReadiness:   query.NewObtainGameReadinessHandler(jobs, defaultInspector, metrics),
			ObtainGameBundle:      query.NewObtainGameBundleHandler(jobs, defaultInspector, metrics),
		},
	}
	for _, option := range options {
		option(application, jobs, metrics)
	}
	return application
}
