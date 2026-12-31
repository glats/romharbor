package compatibility

import (
	"reflect"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
)

func platformOf(t *testing.T, slug string) catalog.Platform {
	t.Helper()
	platform, ok := catalog.PlatformBySlug(slug)
	if !ok {
		t.Fatalf("platform %s missing", slug)
	}
	return platform
}

func gameWithFiles(title string, names ...string) catalog.Game {
	files := make([]catalog.File, 0, len(names))
	for _, name := range names {
		files = append(files, catalog.NewFile(catalog.WithFileName(name)))
	}
	return catalog.NewGame(catalog.WithGameTitle(title), catalog.WithGameFiles(files))
}

func TestKnulliCompatibilityReadsTheNoIntroAndRedumpTags(t *testing.T) {
	n64 := platformOf(t, "n64")
	snes := platformOf(t, "snes")
	psx := platformOf(t, "psx")

	tests := []struct {
		name     string
		game     catalog.Game
		platform catalog.Platform
		want     Compatibility
	}{
		{
			name:     "a spanish translation of a heavy n64 title does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("Banjo-Kazooie (E) (M3) [T+Spa1.1_PacoChan]")),
			platform: n64,
			want:     Compatibility{compatible: false, labels: []string{LabelTranslation, LabelPAL, LabelHeavy}},
		},
		{
			name:     "a spanish translation of goldeneye does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("GoldenEye 007 (E) [T+Spa2.0_Sogun & IlDucci]")),
			platform: n64,
			want:     Compatibility{compatible: false, labels: []string{LabelTranslation, LabelPAL, LabelHeavy}},
		},
		{
			name:     "a verified pal heavy title runs",
			game:     catalog.NewGame(catalog.WithGameTitle("Banjo-Tooie (E) (M4) [!]")),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelGood, LabelPAL, LabelHeavy}},
		},
		{
			name:     "conker is heavy because the default n64 core crashes on it",
			game:     catalog.NewGame(catalog.WithGameTitle("Conker's Bad Fur Day (E) [!]")),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelGood, LabelPAL, LabelHeavy}},
		},
		{
			name:     "a united states release runs without a label",
			game:     catalog.NewGame(catalog.WithGameTitle("Killer Instinct Gold (USA)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a beta does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("Crash Bandicoot (Unknown) (Beta) (1996-02-29)")),
			platform: psx,
			want:     Compatibility{compatible: false, labels: []string{LabelBeta}},
		},
		{
			name:     "a beta disc does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("Final Fantasy IX (USA) (Disc 1) (Beta) (2000-09-06)")),
			platform: psx,
			want:     Compatibility{compatible: false, labels: []string{LabelBeta}},
		},
		{
			name:     "a dated revision runs",
			game:     catalog.NewGame(catalog.WithGameTitle("Metal Gear Solid (USA) (Disc 1) (v1.1)")),
			platform: psx,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a united states n64 title runs",
			game:     catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (USA)")),
			platform: n64,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a japanese revision runs",
			game:     catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (Japan) (Rev A)")),
			platform: n64,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a hack does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game [h1C]")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelHack}},
		},
		{
			name:     "a bad dump does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game [b1]")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelBadDump}},
		},
		{
			name:     "a prototype does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Proto)")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelPrototype}},
		},
		{
			name:     "a spelled out prototype does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Prototype)")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelPrototype}},
		},
		{
			name:     "a demo does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Demo)")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelDemo}},
		},
		{
			name:     "a sample does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Sample)")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelSample}},
		},
		{
			name:     "an unlicensed release does not run",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Unl)")),
			platform: snes,
			want:     Compatibility{compatible: false, labels: []string{LabelUnlicensed}},
		},
		{
			name:     "a european release runs and is labeled pal",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Europe)")),
			platform: snes,
			want:     Compatibility{compatible: true, labels: []string{LabelPAL}},
		},
		{
			name:     "a european release with the short region runs and is labeled pal",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (E)")),
			platform: snes,
			want:     Compatibility{compatible: true, labels: []string{LabelPAL}},
		},
		{
			name:     "an australian release runs and is labeled pal",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Australia)")),
			platform: snes,
			want:     Compatibility{compatible: true, labels: []string{LabelPAL}},
		},
		{
			name:     "an australian release with the short region runs and is labeled pal",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (A)")),
			platform: snes,
			want:     Compatibility{compatible: true, labels: []string{LabelPAL}},
		},
		{
			name:     "a japanese release runs without a label",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Japan)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a japanese release with the short region runs without a label",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (J)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a united states release with the short region runs without a label",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (U)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a world release runs without a label",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (World)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "an unknown tag never makes a game incompatible",
			game:     catalog.NewGame(catalog.WithGameTitle("catalog.Game (Rev B) (v1.2) (Disc 2) [a]")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a title that still carries a file name runs",
			game:     catalog.NewGame(catalog.WithGameTitle("No-Intro - catalog.Game (USA).zip")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := KnulliCompatibility(tt.game, tt.platform)
			if got.Compatible() != tt.want.compatible {
				t.Errorf("KnulliCompatibility(%q).compatible = %t, want %t", tt.game.Title(), got.Compatible(), tt.want.compatible)
			}
			if !reflect.DeepEqual(got.Labels(), tt.want.labels) {
				t.Errorf("KnulliCompatibility(%q).labels = %v, want %v", tt.game.Title(), got.Labels(), tt.want.labels)
			}
		})
	}
}

func TestKnulliCompatibilityIgnoresTheCaseOfTheTitle(t *testing.T) {
	snes := platformOf(t, "snes")
	lower := KnulliCompatibility(catalog.NewGame(catalog.WithGameTitle("game (beta) [h1c] (europe)")), snes)
	upper := KnulliCompatibility(catalog.NewGame(catalog.WithGameTitle("GAME (BETA) [H1C] (EUROPE)")), snes)

	if !reflect.DeepEqual(lower, upper) {
		t.Errorf("KnulliCompatibility is case dependent: %+v and %+v", lower, upper)
	}
	if lower.compatible {
		t.Error("a beta with a hack must not be compatible")
	}
	want := []string{LabelHack, LabelBeta, LabelPAL}
	if !reflect.DeepEqual(lower.labels, want) {
		t.Errorf("labels = %v, want %v", lower.labels, want)
	}
}

func TestKnulliCompatibilityReadsTheTagsOfTheFileNames(t *testing.T) {
	snes := platformOf(t, "snes")
	n64 := platformOf(t, "n64")

	got := KnulliCompatibility(gameWithFiles("catalog.Game", "catalog.Game (Europe).zip"), snes)
	if !got.Compatible() || !reflect.DeepEqual(got.Labels(), []string{LabelPAL}) {
		t.Errorf("a pal file name = %+v, want a compatible pal", got)
	}

	got = KnulliCompatibility(gameWithFiles("catalog.Game", "catalog.Game (Beta).zip"), snes)
	if got.Compatible() || !reflect.DeepEqual(got.Labels(), []string{LabelBeta}) {
		t.Errorf("a beta file name = %+v, want an incompatible beta", got)
	}

	got = KnulliCompatibility(gameWithFiles("catalog.Game", "Banjo-Kazooie (E) (M3) [T+Spa1.1_PacoChan].zip"), n64)
	if got.Compatible() || !reflect.DeepEqual(got.Labels(), []string{LabelTranslation, LabelPAL, LabelHeavy}) {
		t.Errorf("a translated file name = %+v, want an incompatible translation", got)
	}
}

func TestKnulliCompatibilityAppliesThePlatformRules(t *testing.T) {
	n64 := platformOf(t, "n64")
	snes := platformOf(t, "snes")

	tests := []struct {
		name     string
		game     catalog.Game
		platform catalog.Platform
		want     Compatibility
	}{
		{
			name:     "a zipped n64 rom is the preferred format",
			game:     gameWithFiles("Super Mario 64 (USA)", "Super Mario 64 (USA).z64"),
			platform: n64,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a big endian n64 rom is labeled",
			game:     gameWithFiles("Super Mario 64 (USA)", "Super Mario 64 (USA).n64"),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelZ64}},
		},
		{
			name:     "a little endian n64 rom is labeled",
			game:     gameWithFiles("Super Mario 64 (USA)", "Super Mario 64 (USA).v64"),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelZ64}},
		},
		{
			name:     "a format the platform does not accept does not run",
			game:     gameWithFiles("Super Mario 64 (USA)", "Super Mario 64 (USA).sfc"),
			platform: n64,
			want:     Compatibility{compatible: false, labels: []string{LabelFormat}},
		},
		{
			name:     "an archive holds the rom and is not a format",
			game:     gameWithFiles("Super Mario 64 (USA)", "Super Mario 64 (USA).zip"),
			platform: n64,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "a game without files has no format",
			game:     catalog.NewGame(catalog.WithGameTitle("Super Mario 64 (USA)")),
			platform: n64,
			want:     Compatibility{compatible: true},
		},
		{
			name:     "donkey kong 64 is heavy",
			game:     catalog.NewGame(catalog.WithGameTitle("Donkey Kong 64 (USA)")),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelHeavy}},
		},
		{
			name:     "majoras mask is heavy",
			game:     catalog.NewGame(catalog.WithGameTitle("Majoras Mask (USA)")),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelHeavy}},
		},
		{
			name:     "majora's mask is heavy",
			game:     catalog.NewGame(catalog.WithGameTitle("Majora's Mask (USA)")),
			platform: n64,
			want:     Compatibility{compatible: true, labels: []string{LabelHeavy}},
		},
		{
			name:     "a heavy title is heavy only on n64",
			game:     catalog.NewGame(catalog.WithGameTitle("Donkey Kong 64 (USA)")),
			platform: snes,
			want:     Compatibility{compatible: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := KnulliCompatibility(tt.game, tt.platform)
			if got.Compatible() != tt.want.compatible {
				t.Errorf("Compatible = %t, want %t", got.Compatible(), tt.want.compatible)
			}
			if !reflect.DeepEqual(got.Labels(), tt.want.labels) {
				t.Errorf("Labels = %v, want %v", got.Labels(), tt.want.labels)
			}
		})
	}
}

func TestKnulliCompatibilityIsDeterministic(t *testing.T) {
	n64 := platformOf(t, "n64")
	game := catalog.NewGame(catalog.WithGameTitle("Banjo-Kazooie (E) (M3) [T+Spa1.1_PacoChan]"))

	first := KnulliCompatibility(game, n64)
	for range 5 {
		if got := KnulliCompatibility(game, n64); !reflect.DeepEqual(got, first) {
			t.Fatalf("KnulliCompatibility is not deterministic: %+v and %+v", first, got)
		}
	}
}
