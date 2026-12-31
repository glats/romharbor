package adapter

import (
	"context"

	"app.ddd/internal/domain/rom/catalog"
)

type RomSource interface {
	Name() string
	Platforms() []string
	Search(ctx context.Context, q catalog.Query) ([]catalog.Game, error)
}

// RomSearchOnlySource is a source that cannot list a platform: it answers text
// searches only, and is asked nothing else.
type RomSearchOnlySource interface {
	RomSource
	SearchOnly() bool
}

// RomPlatformLister is a search-only source that can still list the platforms
// whose index it browses, so those platforms are not empty without a search.
type RomPlatformLister interface {
	RomSearchOnlySource
	Lists(platform string) bool
}

// RomGameResolver is a source that can rebuild a game from its ID alone, so a
// game found by a search stays reachable after a restart.
type RomGameResolver interface {
	ResolveGame(id string) (catalog.Game, bool)
}

type RomPlatformResolver interface {
	ResolvePlatform(ctx context.Context, id string) (string, bool, error)
}
