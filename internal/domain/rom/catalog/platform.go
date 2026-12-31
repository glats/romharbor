package catalog

import (
	"fmt"
	"path"
	"slices"
)

type Platform struct {
	slug       string
	dir        string
	name       string
	cores      []string
	extensions []string
	queries    []string
	thumbnails string
}

type PlatformOption func(*Platform)

func NewPlatform(opts ...PlatformOption) Platform {
	var p Platform
	for _, opt := range opts {
		opt(&p)
	}
	return p
}

func WithPlatformSlug(slug string) PlatformOption {
	return func(p *Platform) { p.slug = slug }
}

func WithPlatformDir(dir string) PlatformOption {
	return func(p *Platform) { p.dir = dir }
}

func WithPlatformName(name string) PlatformOption {
	return func(p *Platform) { p.name = name }
}

func WithPlatformCores(cores []string) PlatformOption {
	return func(p *Platform) { p.cores = slices.Clone(cores) }
}

func WithPlatformExtensions(extensions []string) PlatformOption {
	return func(p *Platform) { p.extensions = slices.Clone(extensions) }
}

func WithPlatformQueries(queries []string) PlatformOption {
	return func(p *Platform) { p.queries = slices.Clone(queries) }
}

func WithPlatformThumbnails(thumbnails string) PlatformOption {
	return func(p *Platform) { p.thumbnails = thumbnails }
}

func (p Platform) Slug() string         { return p.slug }
func (p Platform) Dir() string          { return p.dir }
func (p Platform) Name() string         { return p.name }
func (p Platform) Cores() []string      { return slices.Clone(p.cores) }
func (p Platform) Extensions() []string { return slices.Clone(p.extensions) }
func (p Platform) Queries() []string    { return slices.Clone(p.queries) }
func (p Platform) Thumbnails() string   { return p.thumbnails }

func (p Platform) LibraryFolder() string {
	if p.dir != "" {
		return p.dir
	}
	return p.slug
}

func (p Platform) Destination() (string, error) {
	folder := p.LibraryFolder()
	if folder == "" {
		return "", ErrNoLibraryFolder
	}
	if !IsPlainName(folder) {
		return "", fmt.Errorf("the library folder %q is not a folder of the library: %w", folder, ErrOutsideLibrary)
	}
	return folder, nil
}

func (p Platform) Accepts(name string) bool {
	return AcceptsExtension(p.extensions, path.Ext(name))
}

var platforms = []Platform{
	{
		slug:       "nes",
		thumbnails: "Nintendo - Nintendo Entertainment System", name: "Nintendo Entertainment System",
		cores:      []string{"fceumm", "nestopia"},
		extensions: []string{".nes", ".unf", ".unif"},
		queries:    []string{"Nintendo Entertainment System", "NES"},
	},
	{
		slug:       "snes",
		thumbnails: "Nintendo - Super Nintendo Entertainment System", name: "Super Nintendo Entertainment System",
		cores:      []string{"snes9x", "bsnes"},
		extensions: []string{".sfc", ".smc", ".smd", ".fig", ".swc"},
		queries:    []string{"Super Nintendo Entertainment System", "SNES"},
	},
	{
		slug:       "gb",
		thumbnails: "Nintendo - Game Boy", name: "Nintendo Game Boy",
		cores:      []string{"gambatte"},
		extensions: []string{".gb"},
		queries:    []string{"Nintendo Game Boy"},
	},
	{
		slug:       "gbc",
		thumbnails: "Nintendo - Game Boy Color", name: "Nintendo Game Boy Color",
		cores:      []string{"gambatte"},
		extensions: []string{".gbc"},
		queries:    []string{"Nintendo Game Boy Color"},
	},
	{
		slug:       "gba",
		thumbnails: "Nintendo - Game Boy Advance", name: "Nintendo Game Boy Advance",
		cores:      []string{"mgba"},
		extensions: []string{".gba"},
		queries:    []string{"Nintendo Game Boy Advance", "GBA"},
	},
	{
		slug:       "genesis",
		thumbnails: "Sega - Mega Drive - Genesis", dir: "megadrive", name: "Sega Mega Drive / Genesis",
		cores:      []string{"genesis_plus_gx"},
		extensions: []string{".md", ".gen", ".bin", ".smd"},
		queries:    []string{"Sega Mega Drive Genesis", "Mega Drive"},
	},
	{
		slug:       "n64",
		thumbnails: "Nintendo - Nintendo 64", name: "Nintendo 64",
		cores:      []string{"mupen64plus_next", "parallel_n64"},
		extensions: []string{".n64", ".z64", ".v64", ".u1", ".ndd"},
		queries:    []string{"Nintendo 64", "N64"},
	},
	{
		slug:       "nds",
		thumbnails: "Nintendo - Nintendo DS", name: "Nintendo DS",
		cores:      []string{"melonds", "desmume"},
		extensions: []string{".nds", ".dsi"},
		queries:    []string{"Nintendo DS", "NDS"},
	},
	{
		slug:       "psx",
		thumbnails: "Sony - PlayStation", name: "Sony PlayStation",
		cores:      []string{"pcsx_rearmed", "mednafen_psx_hw"},
		extensions: []string{".chd", ".cue", ".bin", ".pbp", ".img", ".m3u"},
		queries:    []string{"Sony PlayStation", "PlayStation"},
	},
	{
		slug: "ps2", name: "Sony PlayStation 2",
		cores:      []string{"pcsx2"},
		extensions: []string{".iso", ".chd", ".bin", ".m3u"},
		queries:    []string{"Sony PlayStation 2", "PlayStation 2"},
	},
	{
		slug:       "psp",
		thumbnails: "Sony - PlayStation Portable", name: "Sony PlayStation Portable",
		cores:      []string{"ppsspp"},
		extensions: []string{".iso", ".cso", ".pbp", ".chd"},
		queries:    []string{"Sony PlayStation Portable", "PSP"},
	},
	{
		slug:       "ngc",
		dir:        "gamecube",
		thumbnails: "Nintendo - GameCube", name: "Nintendo GameCube",
		cores:      []string{"dolphin"},
		extensions: []string{".iso", ".gcm", ".rvz", ".wbfs"},
		queries:    []string{"Nintendo GameCube", "GameCube"},
	},
	{
		slug:       "wii",
		thumbnails: "Nintendo - Wii", name: "Nintendo Wii",
		cores:      []string{"dolphin"},
		extensions: []string{".wbfs", ".iso", ".rvz"},
		queries:    []string{"Nintendo Wii"},
	},
	{
		slug:       "n3ds",
		dir:        "3ds",
		thumbnails: "Nintendo - Nintendo 3DS", name: "Nintendo 3DS",
		cores:      []string{"azahar"},
		extensions: []string{".3ds", ".cia", ".cci"},
		queries:    []string{"Nintendo 3DS", "3DS"},
	},
	{
		slug:       "saturn",
		thumbnails: "Sega - Saturn", name: "Sega Saturn",
		cores:      []string{"yabause"},
		extensions: []string{".cue", ".bin", ".mds", ".chd", ".m3u"},
		queries:    []string{"Sega Saturn", "Saturn"},
	},
	{
		slug:       "dc",
		dir:        "dreamcast",
		thumbnails: "Sega - Dreamcast", name: "Sega Dreamcast",
		cores:      []string{"flycast"},
		extensions: []string{".chd", ".gdi", ".cue", ".iso", ".m3u"},
		queries:    []string{"Sega Dreamcast", "Dreamcast"},
	},
	{
		slug: "switch", name: "Nintendo Switch",
		cores:      []string{"yuzu", "ryujinx"},
		extensions: []string{".nsp", ".xci", ".nsz"},
		queries:    []string{"Nintendo Switch"},
	},
	{
		slug: "psvita", name: "Sony PlayStation Vita",
		cores:      []string{"vita3k"},
		extensions: []string{".vpkg"},
		queries:    []string{"Sony PlayStation Vita", "PS Vita"},
	},
	{
		slug: "arcade", dir: "fbneo", name: "Arcade",
		cores:      []string{"fbneo", "mame2003_plus"},
		extensions: []string{".zip", ".7z"},
		queries:    []string{"MAME arcade", "FBNeo"},
	},
	{
		slug:       "atari2600",
		thumbnails: "Atari - 2600", name: "Atari 2600",
		cores:      []string{"stella2014"},
		extensions: []string{".a26", ".bin"},
		queries:    []string{"Atari 2600"},
	},
	{
		slug:       "lynx",
		thumbnails: "Atari - Lynx", name: "Atari Lynx",
		cores:      []string{"handy"},
		extensions: []string{".lnx", ".lyx"},
		queries:    []string{"Atari Lynx"},
	},
	{
		slug: "ngage", name: "Nokia N-Gage",
		cores:      []string{"eka2l1"},
		extensions: []string{".ngage", ".vpl"},
		queries:    []string{"Nokia N-Gage"},
	},
}

func Platforms() []Platform {
	return slices.Clone(platforms)
}

func PlatformBySlug(slug string) (Platform, bool) {
	for _, p := range platforms {
		if p.slug == slug {
			return p, true
		}
	}
	return Platform{}, false
}

func PlatformByDir(dir string) (Platform, bool) {
	for _, p := range platforms {
		if p.dir == dir || p.slug == dir {
			return p, true
		}
	}
	return Platform{}, false
}

type PlatformCount struct {
	platform Platform
	count    int
}

func NewPlatformCount(platform Platform, count int) PlatformCount {
	return PlatformCount{platform: platform, count: count}
}

func (p PlatformCount) Platform() Platform { return p.platform }
func (p PlatformCount) Count() int         { return p.count }
