package compatibility

import (
	"reflect"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
)

func variantTitles(games []catalog.Game) []string {
	out := make([]string, 0, len(games))
	for _, g := range games {
		out = append(out, g.Title())
	}
	return out
}

func TestPreferCompatibleKeepsTheBestVariantOfEveryTitle(t *testing.T) {
	snes := platformOf(t, "snes")

	tests := []struct {
		name  string
		games []catalog.Game
		want  []string
	}{
		{
			name: "the united states release wins over the japanese and the european one",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (Japan) (Rev A)")),
				catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (Europe)")),
				catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (USA)")),
			},
			want: []string{"Super Mario 64 (USA)"},
		},
		{
			name: "the world release wins over the european one",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (Europe)")),
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (World)")),
			},
			want: []string{"catalog.Game (World)"},
		},
		{
			name: "the clean release wins over the translation",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA) [T+Spa1.0_Trans]")),
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA)")),
			},
			want: []string{"catalog.Game (USA)"},
		},
		{
			name: "a pal release wins over a translation of the united states release",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA) [T+Spa1.0_Trans]")),
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (Europe)")),
			},
			want: []string{"catalog.Game (Europe)"},
		},
		{
			name: "the verified dump wins over the plain one",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA)")),
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA) [!]")),
			},
			want: []string{"catalog.Game (USA) [!]"},
		},
		{
			name: "a different title is kept apart",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA)")),
				catalog.NewGame(catalog.WithGameTitle("Other catalog.Game (USA)")),
			},
			want: []string{"catalog.Game (USA)", "Other catalog.Game (USA)"},
		},
		{
			name: "the discs of a multi disc title are kept apart",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("Final Fantasy IX (USA) (Disc 1)")),
				catalog.NewGame(catalog.WithGameTitle("Final Fantasy IX (USA) (Disc 2)")),
			},
			want: []string{"Final Fantasy IX (USA) (Disc 1)", "Final Fantasy IX (USA) (Disc 2)"},
		},
		{
			name: "every variant is kept when none of them is compatible",
			games: []catalog.Game{
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA) (Beta)")),
				catalog.NewGame(catalog.WithGameTitle("catalog.Game (USA) (Proto)")),
			},
			want: []string{"catalog.Game (USA) (Beta)", "catalog.Game (USA) (Proto)"},
		},
		{
			name:  "an empty listing stays empty",
			games: nil,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PreferCompatible(tt.games, snes)
			if !reflect.DeepEqual(variantTitles(got), tt.want) {
				t.Errorf("PreferCompatible = %v, want %v", variantTitles(got), tt.want)
			}
		})
	}
}

func TestPreferCompatibleKeepsTheOrderOfTheListing(t *testing.T) {
	snes := platformOf(t, "snes")
	games := []catalog.Game{
		catalog.NewGame(catalog.WithGameTitle("Zelda (USA)")),
		catalog.NewGame(catalog.WithGameTitle("Mario (USA)")),
		catalog.NewGame(catalog.WithGameTitle("Mario (Europe)")),
	}

	got := PreferCompatible(games, snes)

	want := []string{"Zelda (USA)", "Mario (USA)"}
	if !reflect.DeepEqual(variantTitles(got), want) {
		t.Errorf("PreferCompatible = %v, want %v", variantTitles(got), want)
	}
}

func TestPreferCompatibleDoesNotModifyItsInput(t *testing.T) {
	snes := platformOf(t, "snes")
	games := []catalog.Game{
		catalog.NewGame(catalog.WithGameTitle("Mario (Europe)")),
		catalog.NewGame(catalog.WithGameTitle("Mario (USA)")),
	}

	_ = PreferCompatible(games, snes)

	want := []string{"Mario (Europe)", "Mario (USA)"}
	if !reflect.DeepEqual(variantTitles(games), want) {
		t.Errorf("input changed to %v, want %v", variantTitles(games), want)
	}
}
