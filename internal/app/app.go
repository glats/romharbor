package app

import (
	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
)

type Application struct {
	Command *Command
	Query   *Query
}

type Command struct {
	StartDownload command.StartDownloadHandler
}

type Query struct {
	ListPlatforms         query.ListPlatformsHandler
	ListCatalogPlatforms  query.ListCatalogPlatformsHandler
	ObtainPlatform        query.ObtainPlatformHandler
	EvaluateCompatibility query.EvaluateCompatibilityHandler
	BrowsePlatformGames   query.BrowsePlatformGamesHandler
	SearchGames           query.SearchGamesHandler
	SearchAllGames        query.SearchAllGamesHandler
	ObtainGame            query.ObtainGameHandler
	ListJobs              query.ListJobsHandler
	ObtainJob             query.ObtainJobHandler
	ObtainCover           query.ObtainCoverHandler
	ObtainGameReadiness   query.ObtainGameReadinessHandler
	ObtainGameBundle      query.ObtainGameBundleHandler
}
