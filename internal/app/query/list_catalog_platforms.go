package query

import (
	"context"

	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/catalog"
)

type ListCatalogPlatforms struct{}

type ListCatalogPlatformsHandler decorator.QueryHandler[ListCatalogPlatforms, []catalog.Platform]

type listCatalogPlatformsQuery struct{}

func NewListCatalogPlatformsHandler(metric decorator.MetricsClient) ListCatalogPlatformsHandler {
	return decorator.ApplyQueryDecorators[ListCatalogPlatforms, []catalog.Platform](listCatalogPlatformsQuery{}, metric)
}

func (q listCatalogPlatformsQuery) Handle(_ context.Context, _ ListCatalogPlatforms) ([]catalog.Platform, error) {
	return catalog.Platforms(), nil
}
