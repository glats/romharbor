package query

import (
	"context"

	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/compatibility"
)

type EvaluateCompatibility struct {
	Game catalog.Game
}

type GameCompatibility struct {
	Known      bool
	Compatible bool
	Labels     []string
}

type EvaluateCompatibilityHandler decorator.QueryHandler[EvaluateCompatibility, GameCompatibility]

type evaluateCompatibilityQuery struct{}

func NewEvaluateCompatibilityHandler(metric decorator.MetricsClient) EvaluateCompatibilityHandler {
	return decorator.ApplyQueryDecorators[EvaluateCompatibility, GameCompatibility](evaluateCompatibilityQuery{}, metric)
}

func (q evaluateCompatibilityQuery) Handle(_ context.Context, input EvaluateCompatibility) (GameCompatibility, error) {
	platform, ok := catalog.PlatformBySlug(input.Game.Platform())
	if !ok {
		return GameCompatibility{}, nil
	}
	result := compatibility.KnulliCompatibility(input.Game, platform)
	return GameCompatibility{
		Known:      true,
		Compatible: result.Compatible(),
		Labels:     result.Labels(),
	}, nil
}
