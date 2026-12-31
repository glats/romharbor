package query

import (
	"context"
	"fmt"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/catalog"
)

type ObtainGame struct {
	ID string
}

type ObtainGameHandler decorator.QueryHandler[ObtainGame, catalog.Game]

type obtainGameQuery struct {
	listings adapter.RomListings
}

func NewObtainGameHandler(listings adapter.RomListings, metric decorator.MetricsClient) ObtainGameHandler {
	return decorator.ApplyQueryDecorators[ObtainGame, catalog.Game](obtainGameQuery{listings: listings}, metric)
}

func (q obtainGameQuery) Handle(ctx context.Context, query ObtainGame) (catalog.Game, error) {
	game, ok, err := q.listings.Game(ctx, query.ID)
	if err != nil {
		return catalog.Game{}, fmt.Errorf("look up game %q: %w", query.ID, err)
	}
	if !ok {
		return catalog.Game{}, catalog.ErrGameNotFound
	}
	return game, nil
}
