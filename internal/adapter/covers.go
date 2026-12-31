package adapter

import (
	"context"

	"app.ddd/internal/domain/rom"
)

type RomCovers interface {
	Cover(ctx context.Context, platform, title string) (rom.Cover, error)
}

type RomCoverURLResolver interface {
	CoverURL(platform rom.Platform, title string) string
}
