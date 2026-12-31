package catalog

import (
	"errors"
	"testing"
)

func TestLibraryFoldersAreTheSystemNamesKnulliScans(t *testing.T) {
	want := map[string]string{
		"nes": "nes", "snes": "snes", "gb": "gb", "gbc": "gbc", "gba": "gba",
		"genesis": "megadrive", "n64": "n64", "nds": "nds",
		"psx": "psx", "ps2": "ps2", "psp": "psp",
		"ngc": "gamecube", "wii": "wii", "n3ds": "3ds",
		"saturn": "saturn", "dc": "dreamcast",
		"arcade": "fbneo", "switch": "switch", "psvita": "psvita", "atari2600": "atari2600", "lynx": "lynx",
	}
	for slug, folder := range want {
		platform, ok := PlatformBySlug(slug)
		if !ok {
			t.Errorf("platform %q is missing", slug)
			continue
		}
		got, err := platform.Destination()
		if err != nil || got != folder {
			t.Errorf("%s installs into %q (%v), want %q", slug, got, err, folder)
		}
	}
}

func TestDiscPlatformsAcceptAPlaylistThatKnulliLists(t *testing.T) {
	for _, slug := range []string{"psx", "ps2", "saturn", "dc"} {
		platform, ok := PlatformBySlug(slug)
		if !ok {
			t.Fatalf("platform %q is missing", slug)
		}
		if !AcceptsExtension(platform.extensions, ".m3u") {
			t.Errorf("%s does not accept .m3u", slug)
		}
	}
}

func TestAcceptsExtensionComparesTheExtensionExactly(t *testing.T) {
	if !AcceptsExtension([]string{".sfc", ".smc"}, ".SFC") {
		t.Error("AcceptsExtension() = false, want the case of the extension ignored")
	}
	if AcceptsExtension([]string{".gba"}, ".g") {
		t.Error("AcceptsExtension() = true, want a partial extension refused")
	}
	if AcceptsExtension(nil, "") {
		t.Error("AcceptsExtension() = true, want an empty extension refused")
	}
}

func TestPlatformDestinationRefusesAFolderOutsideTheLibrary(t *testing.T) {
	for _, dir := range []string{".", "..", "../escape", "a/b", "/etc"} {
		platform := Platform{slug: "snes", dir: dir}
		got, err := platform.Destination()
		if err == nil {
			t.Errorf("Destination() = %q, want the folder %q refused", got, dir)
			continue
		}
		if !errors.Is(err, ErrOutsideLibrary) {
			t.Errorf("Destination() error = %v, want ErrOutsideLibrary", err)
		}
	}
}
