package adapter

import (
	"context"

	"app.ddd/internal/domain/rom"
)

type RomListingCache interface {
	Load(platform string) (rom.Listing, error)
	Store(platform string, listing rom.Listing) error
}

type RomListings interface {
	PlatformCounts(ctx context.Context) ([]rom.PlatformCount, error)
	ObtainPlatformListing(ctx context.Context, platform string) (rom.GamePage, error)
	SearchSources(ctx context.Context, text, platform string) (rom.GamePage, error)
	Game(ctx context.Context, id string) (rom.Game, bool, error)
}
