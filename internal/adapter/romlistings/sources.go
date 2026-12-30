package romlistings

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom"
)

// sourceListings answers from the configured sources and keeps nothing.
type sourceListings struct {
	registry *registry
	covers   adapter.RomCoverURLResolver
}

type gamePlatformResolver interface {
	ResolvePlatform(ctx context.Context, id string) (string, bool, error)
}

func (s *sourceListings) fetch(ctx context.Context, platform string) (rom.GamePage, error) {
	page, err := s.registry.search(ctx, rom.NewQuery(rom.WithQueryPlatform(platform)))
	if err != nil {
		return page, err
	}
	games := page.Games()
	for i := range games {
		s.withCover(&games[i])
	}
	return rom.NewGamePage(games, page.FailedSources()), nil
}

func (s *sourceListings) resolvePlatform(ctx context.Context, id string) (string, bool, error) {
	for _, source := range s.registry.sources {
		resolver, ok := source.(gamePlatformResolver)
		if !ok {
			continue
		}
		platform, found, err := resolver.ResolvePlatform(ctx, id)
		if err != nil {
			return "", false, err
		}
		if found {
			return platform, true, nil
		}
	}
	return "", false, nil
}

func (s *sourceListings) search(ctx context.Context, text, platform string) (rom.GamePage, error) {
	if _, ok := rom.PlatformBySlug(platform); platform != "" && !ok {
		return rom.GamePage{}, rom.ErrUnknownPlatform
	}
	found, err := s.registry.search(ctx, rom.NewQuery(rom.WithQueryPlatform(platform), rom.WithQueryText(text)))
	games := found.Games()
	for i := range games {
		s.withCover(&games[i])
	}
	return rom.NewGamePage(games, found.FailedSources()), err
}

func (s *sourceListings) resolve(id string) (rom.Game, bool) {
	for _, source := range s.registry.sources {
		resolver, ok := source.(adapter.RomGameResolver)
		if !ok {
			continue
		}
		if game, found := resolver.ResolveGame(id); found {
			s.withCover(&game)
			return game, true
		}
	}
	return rom.Game{}, false
}

func (s *sourceListings) withCover(game *rom.Game) {
	if s.covers == nil {
		return
	}
	if p, ok := rom.PlatformBySlug(game.Platform()); ok {
		*game = game.WithCover(s.covers.CoverURL(p, game.Title()))
	}
}
