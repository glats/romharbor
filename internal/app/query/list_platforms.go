package query

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/catalog"
)

type ListPlatforms struct{}

type ListPlatformsHandler decorator.QueryHandler[ListPlatforms, []catalog.PlatformCount]

type listPlatformsQuery struct {
	listings adapter.RomListings
}

func NewListPlatformsHandler(listings adapter.RomListings, metric decorator.MetricsClient) ListPlatformsHandler {
	return decorator.ApplyQueryDecorators[ListPlatforms, []catalog.PlatformCount](listPlatformsQuery{listings: listings}, metric)
}

func (q listPlatformsQuery) Handle(ctx context.Context, _ ListPlatforms) ([]catalog.PlatformCount, error) {
	return q.listings.PlatformCounts(ctx)
}
