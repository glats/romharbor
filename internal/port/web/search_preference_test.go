package web

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type platformListings struct {
	uiListings
}

func (l platformListings) ObtainPlatformListing(_ context.Context, platform string) (catalog.GamePage, error) {
	var games []catalog.Game
	for _, g := range l.games {
		if g.Platform() == platform {
			games = append(games, g)
		}
	}
	return catalog.NewGamePage(games, nil), nil
}

func TestGlobalSearchAppliesTheCompatibilityPreference(t *testing.T) {
	clean := uiGame("fixture:clean", "Game (USA)")
	beta := catalog.NewGame(
		catalog.WithGameID("fixture:beta"),
		catalog.WithGameSource("fixture"),
		catalog.WithGamePlatform("snes"),
		catalog.WithGameTitle("Game (Beta)"),
		catalog.WithGameRegion("USA"),
		catalog.WithGameSize(2048),
		catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Game (Beta).sfc"), catalog.WithFileSize(2048))}),
	)
	listings := platformListings{uiListings{games: []catalog.Game{clean, beta}}}
	h := NewHandler(service.NewApp(listings, nil, uiJobs{}))

	rec := uiGet(t, h, "/search?q=Game")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Game (USA)")
	assert.NotContains(t, rec.Body.String(), "Game (Beta)")
}

type failingPlatformListings struct {
	platformListings
	failing string
}

func (l failingPlatformListings) ObtainPlatformListing(ctx context.Context, platform string) (catalog.GamePage, error) {
	if platform == l.failing {
		return catalog.GamePage{}, errors.New("upstream unavailable")
	}
	return l.platformListings.ObtainPlatformListing(ctx, platform)
}

func TestGlobalSearchNamesThePlatformsThatFailed(t *testing.T) {
	listings := failingPlatformListings{platformListings{uiListings{games: []catalog.Game{uiGame("fixture:one", "Game (USA)")}}}, "nes"}
	h := NewHandler(service.NewApp(listings, nil, uiJobs{}))

	rec := uiGet(t, h, "/search?q=Game")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Some sources did not respond: nes")
	assert.Contains(t, rec.Body.String(), "Game (USA)")
}
