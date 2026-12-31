package query

import (
	"context"

	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/catalog"
)

type ObtainPlatform struct {
	Slug string
}

type PlatformDetail struct {
	Platform    catalog.Platform
	Destination string
}

type ObtainPlatformHandler decorator.QueryHandler[ObtainPlatform, PlatformDetail]

type obtainPlatformQuery struct{}

func NewObtainPlatformHandler(metric decorator.MetricsClient) ObtainPlatformHandler {
	return decorator.ApplyQueryDecorators[ObtainPlatform, PlatformDetail](obtainPlatformQuery{}, metric)
}

func (q obtainPlatformQuery) Handle(_ context.Context, input ObtainPlatform) (PlatformDetail, error) {
	platform, ok := catalog.PlatformBySlug(input.Slug)
	if !ok {
		return PlatformDetail{}, catalog.ErrUnknownPlatform
	}
	destination, err := platform.Destination()
	if err != nil {
		return PlatformDetail{}, err
	}
	return PlatformDetail{Platform: platform, Destination: destination}, nil
}
