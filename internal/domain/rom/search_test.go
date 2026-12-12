package rom

import (
	"reflect"
	"testing"
)

func TestMatchesTitleNormalizesTheQueryAndTheTitle(t *testing.T) {
	cases := []struct {
		title string
		text  string
		want  bool
	}{
		{"Jackie Chan Stuntmaster (USA).chd", "jackie chan stuntmaster", true},
		{"Jackie Chan Stuntmaster (USA).chd", "stuntmaster jackie chan", true},
		{"Jackie Chan Stuntmaster (USA).chd", "stunt master", true},
		{"Jackie Chan Stuntmaster (USA).chd", "Stuntmaster USA", true},
		{"Jackie Chan Stuntmaster (USA).chd", "jackie stunt", true},
		{"Jackie Chan Stuntmaster (USA).chd", "jackie chan stuntmaster 2", false},
		{"Jackie Chan Stuntmaster (USA).chd", "crash", false},
		{"Final Fantasy VII (USA) (Disc 1)", "Final Fantasy 7", true},
		{"Legend of Zelda, The - A Link to the Past (USA)", "the legend of zelda", true},
		{"Pokémon Red (USA)", "pokemon", true},
		{"Tony Hawks Pro Skater (USA)", "tony hawk pro skater", true},
		{"Tony Hawks Pro Skater (USA)", "tony hawk's pro skater", true},
		{"Jak and Daxter", "jak & daxter", true},
		{"Anything", "   ", true},
	}
	for _, c := range cases {
		if got := MatchesTitle(c.title, c.text); got != c.want {
			t.Errorf("MatchesTitle(%q, %q) = %v, want %v", c.title, c.text, got, c.want)
		}
	}
}

func TestFilterByTitleKeepsTheInputOrderAndLeavesItUntouched(t *testing.T) {
	games := []Game{{ID: "a", Title: "Zelda II"}, {ID: "b", Title: "Tetris"}, {ID: "c", Title: "Zelda"}}
	got := FilterByTitle(games, "zelda")
	if want := []string{"Zelda II", "Zelda"}; !reflect.DeepEqual(titles(got), want) {
		t.Fatalf("FilterByTitle = %v, want %v", titles(got), want)
	}
	if want := []string{"Zelda II", "Tetris", "Zelda"}; !reflect.DeepEqual(titles(games), want) {
		t.Fatalf("input changed to %v, want %v", titles(games), want)
	}
}

func TestRankByRelevancePutsTheClosestTitleFirst(t *testing.T) {
	games := []Game{
		{ID: "1", Title: "Felony Driver (USA)"},
		{ID: "2", Title: "Driver 2 (USA)"},
		{ID: "3", Title: "Driver (USA)"},
	}
	RankByRelevance(games, "driver")
	if want := []string{"Driver (USA)", "Driver 2 (USA)", "Felony Driver (USA)"}; !reflect.DeepEqual(titles(games), want) {
		t.Fatalf("RankByRelevance = %v, want %v", titles(games), want)
	}
}

func TestRankByRelevanceKeepsEqualRanksInOrder(t *testing.T) {
	games := []Game{{ID: "1", Title: "Mario B"}, {ID: "2", Title: "Mario A"}}
	RankByRelevance(games, "mario")
	if want := []string{"Mario B", "Mario A"}; !reflect.DeepEqual(titles(games), want) {
		t.Fatalf("RankByRelevance = %v, want %v", titles(games), want)
	}
}

func TestCollapseMirrorsKeepsTheFirstSourceAndNamesTheOthers(t *testing.T) {
	games := []Game{
		{ID: "archive.org:a", Source: "archive.org", Platform: "psx", Title: "Crash Bandicoot (USA).chd"},
		{ID: "lolroms:b", Source: "lolroms", Platform: "psx", Title: "Crash Bandicoot (USA)"},
		{ID: "lolroms:c", Source: "lolroms", Platform: "psx", Title: "Crash Bandicoot (USA).chd"},
		{ID: "archive.org:d", Source: "archive.org", Platform: "ps2", Title: "Crash Bandicoot (USA).chd"},
	}
	got := CollapseMirrors(games)
	if len(got) != 2 {
		t.Fatalf("CollapseMirrors = %v, want 2 games", titles(got))
	}
	if got[0].ID != "archive.org:a" || !reflect.DeepEqual(got[0].Mirrors, []string{"lolroms"}) {
		t.Fatalf("first game = %s mirrors %v, want archive.org:a mirrored by lolroms", got[0].ID, got[0].Mirrors)
	}
	if got[1].ID != "archive.org:d" || got[1].Mirrors != nil {
		t.Fatalf("second game = %s mirrors %v, want archive.org:d without mirrors", got[1].ID, got[1].Mirrors)
	}
	if games[0].Mirrors != nil {
		t.Fatalf("input game changed: mirrors %v", games[0].Mirrors)
	}
}
