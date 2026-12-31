package query

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/common/model"
	"app.ddd/internal/domain/rom"
)

type BrowsePlatformGames struct {
	Platform string
	Offset   int
	Limit    int
}

type PaginatedGames struct {
	Page          model.Paginator[rom.Game]
	FailedSources []string
}

type BrowsePlatformGamesHandler decorator.QueryHandler[BrowsePlatformGames, PaginatedGames]

type browsePlatformGamesQuery struct {
	listings adapter.RomListings
}

func NewBrowsePlatformGamesHandler(listings adapter.RomListings, metric decorator.MetricsClient) BrowsePlatformGamesHandler {
	return decorator.ApplyQueryDecorators[BrowsePlatformGames, PaginatedGames](browsePlatformGamesQuery{listings: listings}, metric)
}

func (q browsePlatformGamesQuery) Handle(ctx context.Context, query BrowsePlatformGames) (PaginatedGames, error) {
	listing, err := q.listings.ObtainPlatformListing(ctx, query.Platform)
	if err != nil {
		return PaginatedGames{}, err
	}
	return PaginatedGames{
		Page:          model.PaginateOffset(preferCompatible(listing.Games(), query.Platform), query.Offset, query.Limit),
		FailedSources: listing.FailedSources(),
	}, nil
}

func preferCompatible(games []rom.Game, slug string) []rom.Game {
	platform, ok := rom.PlatformBySlug(slug)
	if !ok {
		return games
	}
	return rom.PreferCompatible(games, platform)
}
