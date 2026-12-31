package query

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/catalog"
)

type fixtureSource struct {
	games []catalog.Game
}

type searchOnlySource struct{ fixtureSource }

func (searchOnlySource) SearchOnly() bool { return true }

func (f fixtureSource) Name() string        { return "fixture" }
func (f fixtureSource) Platforms() []string { return nil }
func (f fixtureSource) Search(_ context.Context, q catalog.Query) ([]catalog.Game, error) {
	var out []catalog.Game
	for _, g := range f.games {
		if q.Platform() == "" || g.Platform() == q.Platform() {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f fixtureSource) ResolvePlatform(_ context.Context, id string) (string, bool, error) {
	for _, g := range f.games {
		if g.ID() == id {
			return g.Platform(), true, nil
		}
	}
	return "", false, nil
}

type noCache struct{}

func (noCache) Load(string) (catalog.Listing, error) { return catalog.Listing{}, errors.New("missing") }
func (noCache) Store(string, catalog.Listing) error  { return nil }

func newListings(games ...catalog.Game) *romlistings.Listings {
	return romlistings.NewListings([]adapter.RomSource{fixtureSource{games: games}}, noCache{}, time.Hour)
}

func TestBrowsePlatformGamesPagesTheListing(t *testing.T) {
	handler := NewBrowsePlatformGamesHandler(newListings(
		catalog.NewGame(catalog.WithGameID("1"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Super Mario World")),
		catalog.NewGame(catalog.WithGameID("2"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Zelda")),
		catalog.NewGame(catalog.WithGameID("3"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario Kart")),
	), metric.NoOp{})

	page, err := handler.Handle(context.Background(), BrowsePlatformGames{Platform: "snes", Offset: 1, Limit: 1})

	require.NoError(t, err)
	require.Len(t, page.Page.Items, 1)
	assert.Equal(t, "2", page.Page.Items[0].ID())
	assert.EqualValues(t, 3, page.Page.TotalItems)
	assert.True(t, page.Page.HasPrev())
	assert.True(t, page.Page.HasNext())
}

func TestBrowsePlatformGamesRejectsUnknownPlatforms(t *testing.T) {
	_, err := NewBrowsePlatformGamesHandler(newListings(), metric.NoOp{}).Handle(context.Background(), BrowsePlatformGames{Platform: "../neighbor"})

	assert.ErrorIs(t, err, catalog.ErrUnknownPlatform)
}

func TestBrowsePlatformGamesKeepsTheCompatibleVariantOfATitle(t *testing.T) {
	handler := NewBrowsePlatformGamesHandler(newListings(
		catalog.NewGame(catalog.WithGameID("1"), catalog.WithGamePlatform("n64"), catalog.WithGameTitle("Banjo-Kazooie (E) (M3) [T+Spa1.1_PacoChan]"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Banjo-Kazooie (E) (M3) [T+Spa1.1_PacoChan].z64"))})),
		catalog.NewGame(catalog.WithGameID("2"), catalog.WithGamePlatform("n64"), catalog.WithGameTitle("Banjo-Kazooie (USA)"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Banjo-Kazooie (USA).z64"))})),
		catalog.NewGame(catalog.WithGameID("3"), catalog.WithGamePlatform("n64"), catalog.WithGameTitle("Only Translated (E) [T+Spa1.0_Someone]"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Only Translated (E) [T+Spa1.0_Someone].z64"))})),
	), metric.NoOp{})

	page, err := handler.Handle(context.Background(), BrowsePlatformGames{Platform: "n64", Limit: 10})

	require.NoError(t, err)
	var ids []string
	for _, g := range page.Page.Items {
		ids = append(ids, g.ID())
	}
	assert.ElementsMatch(t, []string{"2", "3"}, ids)
}
