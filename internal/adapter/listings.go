package adapter

import (
	"context"

	"app.ddd/internal/domain/rom/catalog"
)

type RomListingCache interface {
	Load(platform string) (catalog.Listing, error)
	Store(platform string, listing catalog.Listing) error
}

type RomListings interface {
	PlatformCounts(ctx context.Context) ([]catalog.PlatformCount, error)
	ObtainPlatformListing(ctx context.Context, platform string) (catalog.GamePage, error)
	SearchSources(ctx context.Context, text, platform string) (catalog.GamePage, error)
	Game(ctx context.Context, id string) (catalog.Game, bool, error)
}
