package adapter

import (
	"context"

	"app.ddd/internal/domain/rom/catalog"
)

type RomCovers interface {
	Cover(ctx context.Context, platform, title string) (catalog.Cover, error)
}

type RomCoverURLResolver interface {
	CoverURL(platform catalog.Platform, title string) string
}
