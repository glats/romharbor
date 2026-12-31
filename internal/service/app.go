package service

import (
	"app.ddd/internal/adapter"
	"app.ddd/internal/app"
	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/common/metric"
)

type Option func(*app.Application, adapter.RomJobStore, decorator.MetricsClient)

func WithGameInspector(inspector adapter.RomGameInspector) Option {
	return func(application *app.Application, jobs adapter.RomJobStore, metrics decorator.MetricsClient) {
		application.Query.ObtainGameReadiness = query.NewObtainGameReadinessHandler(jobs, inspector, metrics)
		application.Query.ObtainGameBundle = query.NewObtainGameBundleHandler(jobs, inspector, metrics)
	}
}

func WithCovers(covers adapter.RomCovers) Option {
	return func(application *app.Application, _ adapter.RomJobStore, metrics decorator.MetricsClient) {
		application.Query.ObtainCover = query.NewObtainCoverHandler(covers, metrics)
	}
}

func NewApp(listings adapter.RomListings, downloads adapter.RomDownloads, jobs adapter.RomJobStore, options ...Option) *app.Application {
	metrics := metric.NoOp{}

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
		},
	}
	for _, option := range options {
		option(application, jobs, metrics)
	}
	return application
}
