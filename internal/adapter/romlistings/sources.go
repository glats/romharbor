package romlistings

import (
	"context"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
)

// sourceListings answers from the configured sources and keeps nothing.
type sourceListings struct {
	registry *registry
	covers   adapter.RomCoverURLResolver
}

func (s *sourceListings) fetch(ctx context.Context, platform string) (catalog.GamePage, error) {
	page, err := s.registry.search(ctx, catalog.NewQuery(catalog.WithQueryPlatform(platform)))
	if err != nil {
		return page, err
	}
	games := page.Games()
	for i := range games {
		s.withCover(&games[i])
	}
	return catalog.NewGamePage(games, page.FailedSources()), nil
}

func (s *sourceListings) resolvePlatform(ctx context.Context, id string) (string, bool, error) {
	for _, source := range s.registry.sources {
		resolver, ok := source.(adapter.RomPlatformResolver)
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

func (s *sourceListings) search(ctx context.Context, text, platform string) (catalog.GamePage, error) {
	if _, ok := catalog.PlatformBySlug(platform); platform != "" && !ok {
		return catalog.GamePage{}, catalog.ErrUnknownPlatform
	}
	found, err := s.registry.search(ctx, catalog.NewQuery(catalog.WithQueryPlatform(platform), catalog.WithQueryText(text)))
	games := found.Games()
	for i := range games {
		s.withCover(&games[i])
	}
	return catalog.NewGamePage(games, found.FailedSources()), err
}

func (s *sourceListings) resolve(id string) (catalog.Game, bool) {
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
	return catalog.Game{}, false
}

func (s *sourceListings) withCover(game *catalog.Game) {
	if s.covers == nil {
		return
	}
	if p, ok := catalog.PlatformBySlug(game.Platform()); ok {
		*game = game.WithCover(s.covers.CoverURL(p, game.Title()))
	}
}
