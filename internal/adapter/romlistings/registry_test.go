package romlistings

import (
	"context"
	"testing"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
)

func TestRegistrySkipsSourcesWithoutPlatform(t *testing.T) {
	r := newRegistry([]adapter.RomSource{
		&fakeSource{name: "all", games: []catalog.Game{catalog.NewGame(catalog.WithGameID("a"), catalog.WithGameSource("all"))}},
		&fakeSource{name: "snes-only", platforms: []string{"snes"}, games: []catalog.Game{catalog.NewGame(catalog.WithGameID("b"), catalog.WithGameSource("snes-only"))}},
	}, DefaultSourceTimeout)
	games, err := r.search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gb")))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(games.Games()) != 1 || games.Games()[0].Source() != "all" {
		t.Fatalf("got %+v", games)
	}
}

func TestRegistryKeepsFirstOccurrenceOfEachGameID(t *testing.T) {
	r := newRegistry([]adapter.RomSource{
		&fakeSource{name: "first", games: []catalog.Game{catalog.NewGame(catalog.WithGameID("same"), catalog.WithGameSource("first"))}},
		&fakeSource{name: "second", games: []catalog.Game{catalog.NewGame(catalog.WithGameID("same"), catalog.WithGameSource("second")), catalog.NewGame(catalog.WithGameID("other"), catalog.WithGameSource("second"))}},
	}, DefaultSourceTimeout)
	games, err := r.search(context.Background(), catalog.Query{})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(games.Games()) != 2 || games.Games()[0].Source() != "first" || games.Games()[1].ID() != "other" {
		t.Fatalf("got %+v", games)
	}
}

type fakeSource struct {
	name      string
	platforms []string
	games     []catalog.Game
}

func (f *fakeSource) Name() string        { return f.name }
func (f *fakeSource) Platforms() []string { return f.platforms }
func (f *fakeSource) Search(context.Context, catalog.Query) ([]catalog.Game, error) {
	return f.games, nil
}

type listerSource struct {
	fakeSource
	lists string
}

func (l *listerSource) SearchOnly() bool       { return true }
func (l *listerSource) Lists(slug string) bool { return slug == l.lists }

func TestRegistryAsksASearchOnlyListerForItsPlatformsWithoutText(t *testing.T) {
	lister := &listerSource{fakeSource: fakeSource{name: "lister", games: []catalog.Game{catalog.NewGame(catalog.WithGameID("x"), catalog.WithGameSource("lister"))}}, lists: "lynx"}
	r := newRegistry([]adapter.RomSource{lister}, DefaultSourceTimeout)

	listed, err := r.search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("lynx")))
	if err != nil || len(listed.Games()) != 1 {
		t.Fatalf("lynx listing = %+v, %v", listed, err)
	}
	other, err := r.search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("snes")))
	if err != nil || len(other.Games()) != 0 {
		t.Fatalf("snes listing = %+v, %v", other, err)
	}
	searched, err := r.search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("snes"), catalog.WithQueryText("mario")))
	if err != nil || len(searched.Games()) != 1 {
		t.Fatalf("search = %+v, %v", searched, err)
	}
}
