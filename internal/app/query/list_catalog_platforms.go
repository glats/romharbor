package query

import (
	"context"

	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom"
)

type ListCatalogPlatforms struct{}

type ListCatalogPlatformsHandler decorator.QueryHandler[ListCatalogPlatforms, []rom.Platform]

type listCatalogPlatformsQuery struct{}

func NewListCatalogPlatformsHandler(metric decorator.MetricsClient) ListCatalogPlatformsHandler {
	return decorator.ApplyQueryDecorators[ListCatalogPlatforms, []rom.Platform](listCatalogPlatformsQuery{}, metric)
}

func (q listCatalogPlatformsQuery) Handle(_ context.Context, _ ListCatalogPlatforms) ([]rom.Platform, error) {
	return rom.Platforms(), nil
}
