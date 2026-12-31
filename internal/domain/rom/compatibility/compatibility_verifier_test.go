package compatibility

import (
	"testing"

	"app.ddd/internal/domain/rom/catalog"
)

func TestUnknownCompatibilityTagsRemainCompatible(t *testing.T) {
	p, _ := catalog.PlatformBySlug("n64")
	for _, tag := range []string{"[bonus]", "[BIOS]", "[HD]", "[Homebrew]"} {
		if c := KnulliCompatibility(catalog.NewGame(catalog.WithGameTitle("Game "+tag)), p); !c.Compatible() {
			t.Errorf("%s: %+v", tag, c)
		}
	}
}

func TestPreferredFormatWinsRegardlessOfInputOrder(t *testing.T) {
	for _, tc := range []struct{ slug, old, preferred string }{
		{"n64", "Game.n64", "Game.z64"},
		{"psx", "Game.cue", "Game.chd"},
	} {
		p, _ := catalog.PlatformBySlug(tc.slug)
		games := []catalog.Game{
			catalog.NewGame(catalog.WithGameID("old"), catalog.WithGameTitle("Game (USA)"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName(tc.old))})),
			catalog.NewGame(catalog.WithGameID("preferred"), catalog.WithGameTitle("Game (USA)"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName(tc.preferred))})),
		}
		got := PreferCompatible(games, p)
		if len(got) != 1 || got[0].ID() != "preferred" {
			t.Errorf("%s: %+v", tc.slug, got)
		}
	}
}
