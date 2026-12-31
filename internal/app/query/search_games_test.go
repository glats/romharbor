package query

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom/catalog"
)

func TestSearchGamesFiltersTheListingByTextIgnoringCase(t *testing.T) {
	handler := NewSearchGamesHandler(newListings(
		catalog.NewGame(catalog.WithGameID("1"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Super Mario World")),
		catalog.NewGame(catalog.WithGameID("2"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Zelda")),
		catalog.NewGame(catalog.WithGameID("3"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario Kart")),
	), metric.NoOp{})

	matches, err := handler.Handle(context.Background(), SearchGames{Platform: "snes", Text: "MARIO", Limit: 10})

	require.NoError(t, err)
	require.Len(t, matches.Page.Items, 2)
	for _, game := range matches.Page.Items {
		assert.True(t, strings.Contains(strings.ToLower(game.Title()), "mario"), game.Title())
	}
}

func TestSearchGamesListsAGameOnceWhenTheListingAndTheSearchBothReturnIt(t *testing.T) {
	listed := fixtureSource{games: []catalog.Game{catalog.NewGame(catalog.WithGameID("same"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario Listed"))}}
	found := searchOnlySource{fixtureSource{games: []catalog.Game{
		catalog.NewGame(catalog.WithGameID("same"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario Found")),
		catalog.NewGame(catalog.WithGameID("other"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario Other")),
	}}}
	listings := romlistings.NewListings([]adapter.RomSource{listed, found}, noCache{}, time.Hour)

	page, err := NewSearchGamesHandler(listings, metric.NoOp{}).Handle(context.Background(), SearchGames{Platform: "snes", Text: "mario", Limit: 10})

	require.NoError(t, err)
	var titles []string
	for _, game := range page.Page.Items {
		titles = append(titles, game.Title())
	}
	assert.Equal(t, []string{"Mario Listed", "Mario Other"}, titles)
}

func TestSearchGamesPagesTheMatches(t *testing.T) {
	handler := NewSearchGamesHandler(newListings(
		catalog.NewGame(catalog.WithGameID("1"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario A")),
		catalog.NewGame(catalog.WithGameID("2"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Mario B")),
		catalog.NewGame(catalog.WithGameID("3"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Zelda")),
	), metric.NoOp{})

	page, err := handler.Handle(context.Background(), SearchGames{Platform: "snes", Text: "mario", Offset: 1, Limit: 1})

	require.NoError(t, err)
	require.Len(t, page.Page.Items, 1)
	assert.Equal(t, "2", page.Page.Items[0].ID())
}

func TestSearchGamesRejectsUnknownPlatforms(t *testing.T) {
	_, err := NewSearchGamesHandler(newListings(), metric.NoOp{}).Handle(context.Background(), SearchGames{Platform: "../neighbor", Text: "mario"})

	assert.ErrorIs(t, err, catalog.ErrUnknownPlatform)
}

type scriptedListings struct {
	listing    catalog.GamePage
	listingErr error
	found      catalog.GamePage
	foundErr   error
}

func (s scriptedListings) PlatformCounts(context.Context) ([]catalog.PlatformCount, error) {
	return nil, nil
}

func (s scriptedListings) ObtainPlatformListing(context.Context, string) (catalog.GamePage, error) {
	return s.listing, s.listingErr
}

func (s scriptedListings) SearchSources(context.Context, string, string) (catalog.GamePage, error) {
	return s.found, s.foundErr
}

func (s scriptedListings) Game(context.Context, string) (catalog.Game, bool, error) {
	return catalog.Game{}, false, nil
}

func TestSearchGamesKeepsTheListingWhenTheSearchFailsAndReportsFailedSources(t *testing.T) {
	listings := scriptedListings{
		listing:  catalog.NewGamePage([]catalog.Game{catalog.NewGame(catalog.WithGameID("1"), catalog.WithGameTitle("Mario"))}, []string{"a"}),
		found:    catalog.NewGamePage(nil, []string{"b"}),
		foundErr: errors.New("search down"),
	}

	page, err := NewSearchGamesHandler(listings, metric.NoOp{}).Handle(context.Background(), SearchGames{Text: "mario", Limit: 10})

	require.NoError(t, err)
	assert.Len(t, page.Page.Items, 1)
	assert.Equal(t, []string{"a", "b"}, page.FailedSources)
}

func TestSearchGamesKeepsTheFoundGamesWhenTheListingFails(t *testing.T) {
	listings := scriptedListings{
		listingErr: errors.New("listing down"),
		found:      catalog.NewGamePage([]catalog.Game{catalog.NewGame(catalog.WithGameID("9"), catalog.WithGameTitle("Mario Found"))}, nil),
	}

	page, err := NewSearchGamesHandler(listings, metric.NoOp{}).Handle(context.Background(), SearchGames{Text: "mario", Limit: 10})

	require.NoError(t, err)
	assert.Len(t, page.Page.Items, 1)
}

func TestSearchGamesFailsWhenNothingWasFoundAndASideFailed(t *testing.T) {
	listingDown := errors.New("listing down")
	searchDown := errors.New("search down")

	_, err := NewSearchGamesHandler(scriptedListings{listingErr: listingDown}, metric.NoOp{}).Handle(context.Background(), SearchGames{Text: "x"})
	assert.ErrorIs(t, err, listingDown)

	_, err = NewSearchGamesHandler(scriptedListings{foundErr: searchDown}, metric.NoOp{}).Handle(context.Background(), SearchGames{Text: "x"})
	assert.ErrorIs(t, err, searchDown)
}
