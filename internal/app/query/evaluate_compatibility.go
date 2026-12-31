package query

import (
	"context"

	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom"
)

type EvaluateCompatibility struct {
	Game rom.Game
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
	platform, ok := rom.PlatformBySlug(input.Game.Platform())
	if !ok {
		return GameCompatibility{}, nil
	}
	result := rom.KnulliCompatibility(input.Game, platform)
	return GameCompatibility{
		Known:      true,
		Compatible: result.Compatible(),
		Labels:     result.Labels(),
	}, nil
}
