package app

import (
	"app.ddd/internal/app/command"
	"app.ddd/internal/app/query"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom"
)

type Application struct {
	Command *Command
	Query   *Query
}

type Command struct {
	StartDownload decorator.CommandHandler[command.StartDownload]
}

type Query struct {
	ListPlatforms       decorator.QueryHandler[query.ListPlatforms, []rom.PlatformCount]
	BrowsePlatformGames decorator.QueryHandler[query.BrowsePlatformGames, rom.GamePage]
	SearchGames         decorator.QueryHandler[query.SearchGames, rom.GamePage]
	SearchAllGames      decorator.QueryHandler[query.SearchAllGames, query.SearchAllGamesResult]
	ObtainGame          decorator.QueryHandler[query.ObtainGame, rom.Game]
	ListJobs            decorator.QueryHandler[query.ListJobs, []rom.Job]
	ObtainJob           decorator.QueryHandler[query.ObtainJob, rom.Job]
	ObtainCover         decorator.QueryHandler[query.ObtainCover, rom.Cover]
	ObtainGameReadiness decorator.QueryHandler[query.ObtainGameReadiness, rom.GameReadiness]
	ObtainGameBundle    decorator.QueryHandler[query.ObtainGameBundle, query.GameBundle]
}
