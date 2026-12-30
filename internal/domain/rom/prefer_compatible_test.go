package rom

import (
	"reflect"
	"testing"
)

func variantTitles(games []Game) []string {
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
		games []Game
		want  []string
	}{
		{
			name: "the united states release wins over the japanese and the european one",
			games: []Game{
				NewGame(WithGameTitle("Super Mario 64 (Japan) (Rev A)")),
				NewGame(WithGameTitle("Super Mario 64 (Europe)")),
				NewGame(WithGameTitle("Super Mario 64 (USA)")),
			},
			want: []string{"Super Mario 64 (USA)"},
		},
		{
			name: "the world release wins over the european one",
			games: []Game{
				NewGame(WithGameTitle("Game (Europe)")),
				NewGame(WithGameTitle("Game (World)")),
			},
			want: []string{"Game (World)"},
		},
		{
			name: "the clean release wins over the translation",
			games: []Game{
				NewGame(WithGameTitle("Game (USA) [T+Spa1.0_Trans]")),
				NewGame(WithGameTitle("Game (USA)")),
			},
			want: []string{"Game (USA)"},
		},
		{
			name: "a pal release wins over a translation of the united states release",
			games: []Game{
				NewGame(WithGameTitle("Game (USA) [T+Spa1.0_Trans]")),
				NewGame(WithGameTitle("Game (Europe)")),
			},
			want: []string{"Game (Europe)"},
		},
		{
			name: "the verified dump wins over the plain one",
			games: []Game{
				NewGame(WithGameTitle("Game (USA)")),
				NewGame(WithGameTitle("Game (USA) [!]")),
			},
			want: []string{"Game (USA) [!]"},
		},
		{
			name: "a different title is kept apart",
			games: []Game{
				NewGame(WithGameTitle("Game (USA)")),
				NewGame(WithGameTitle("Other Game (USA)")),
			},
			want: []string{"Game (USA)", "Other Game (USA)"},
		},
		{
			name: "the discs of a multi disc title are kept apart",
			games: []Game{
				NewGame(WithGameTitle("Final Fantasy IX (USA) (Disc 1)")),
				NewGame(WithGameTitle("Final Fantasy IX (USA) (Disc 2)")),
			},
			want: []string{"Final Fantasy IX (USA) (Disc 1)", "Final Fantasy IX (USA) (Disc 2)"},
		},
		{
			name: "every variant is kept when none of them is compatible",
			games: []Game{
				NewGame(WithGameTitle("Game (USA) (Beta)")),
				NewGame(WithGameTitle("Game (USA) (Proto)")),
			},
			want: []string{"Game (USA) (Beta)", "Game (USA) (Proto)"},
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
	games := []Game{
		NewGame(WithGameTitle("Zelda (USA)")),
		NewGame(WithGameTitle("Mario (USA)")),
		NewGame(WithGameTitle("Mario (Europe)")),
	}

	got := PreferCompatible(games, snes)

	want := []string{"Zelda (USA)", "Mario (USA)"}
	if !reflect.DeepEqual(variantTitles(got), want) {
		t.Errorf("PreferCompatible = %v, want %v", variantTitles(got), want)
	}
}

func TestPreferCompatibleDoesNotModifyItsInput(t *testing.T) {
	snes := platformOf(t, "snes")
	games := []Game{
		NewGame(WithGameTitle("Mario (Europe)")),
		NewGame(WithGameTitle("Mario (USA)")),
	}

	_ = PreferCompatible(games, snes)

	want := []string{"Mario (Europe)", "Mario (USA)"}
	if !reflect.DeepEqual(variantTitles(games), want) {
		t.Errorf("input changed to %v, want %v", variantTitles(games), want)
	}
}
