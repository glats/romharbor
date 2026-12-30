package romcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom"
)

var ErrCorrupt = errors.New("corrupt listing cache entry")

type Cache struct {
	dir string
}

var _ adapter.RomListingCache = (*Cache)(nil)

type cachedFile struct {
	Name    string
	Size    int64
	MD5     string
	SHA1    string
	SHA256  string
	URL     string
	Archive bool
}

type cachedGame struct {
	ID          string
	Source      string
	Platform    string
	Title       string
	Region      string
	Size        int64
	Cover       string
	Screenshots []string
	PageURL     string
	Files       []cachedFile
}

type listingFile struct {
	Fetched time.Time    `json:"fetched"`
	Games   []cachedGame `json:"games"`
}

func toCachedFiles(files []rom.File) []cachedFile {
	if files == nil {
		return nil
	}
	out := make([]cachedFile, 0, len(files))
	for _, f := range files {
		out = append(out, cachedFile{
			Name:    f.Name(),
			Size:    f.Size(),
			MD5:     f.MD5(),
			SHA1:    f.SHA1(),
			SHA256:  f.SHA256(),
			URL:     f.URL(),
			Archive: f.Archive(),
		})
	}
	return out
}

func fromCachedFiles(files []cachedFile) []rom.File {
	if files == nil {
		return nil
	}
	out := make([]rom.File, 0, len(files))
	for _, f := range files {
		out = append(out, rom.NewFile(
			rom.WithFileName(f.Name),
			rom.WithFileSize(f.Size),
			rom.WithFileMD5(f.MD5),
			rom.WithFileSHA1(f.SHA1),
			rom.WithFileSHA256(f.SHA256),
			rom.WithFileURL(f.URL),
			rom.WithFileArchive(f.Archive),
		))
	}
	return out
}

func toCachedGames(games []rom.Game) []cachedGame {
	if games == nil {
		return nil
	}
	out := make([]cachedGame, 0, len(games))
	for _, g := range games {
		out = append(out, cachedGame{
			ID:          g.ID(),
			Source:      g.Source(),
			Platform:    g.Platform(),
			Title:       g.Title(),
			Region:      g.Region(),
			Size:        g.Size(),
			Cover:       g.Cover(),
			Screenshots: g.Screenshots(),
			PageURL:     g.PageURL(),
			Files:       toCachedFiles(g.Files()),
		})
	}
	return out
}

func fromCachedGames(games []cachedGame) []rom.Game {
	if games == nil {
		return nil
	}
	out := make([]rom.Game, 0, len(games))
	for _, g := range games {
		out = append(out, rom.NewGame(
			rom.WithGameID(g.ID),
			rom.WithGameSource(g.Source),
			rom.WithGamePlatform(g.Platform),
			rom.WithGameTitle(g.Title),
			rom.WithGameRegion(g.Region),
			rom.WithGameSize(g.Size),
			rom.WithGameCover(g.Cover),
			rom.WithGameScreenshots(g.Screenshots),
			rom.WithGamePageURL(g.PageURL),
			rom.WithGameFiles(fromCachedFiles(g.Files)),
		))
	}
	return out
}

func New(dir string) *Cache {
	return &Cache{dir: dir}
}

func (c *Cache) Load(platform string) (rom.Listing, error) {
	path, err := c.path(platform)
	if err != nil {
		return rom.Listing{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return rom.Listing{}, fmt.Errorf("cache %s: %w", platform, err)
		}
		return rom.Listing{}, fmt.Errorf("%w: %s: %w", ErrCorrupt, platform, err)
	}
	var file listingFile
	if err := json.Unmarshal(data, &file); err != nil {
		return rom.Listing{}, fmt.Errorf("%w: %s: %w", ErrCorrupt, platform, err)
	}
	return rom.NewListing(file.Fetched, fromCachedGames(file.Games)), nil
}

func (c *Cache) Store(platform string, listing rom.Listing) error {
	path, err := c.path(platform)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return fmt.Errorf("cache directory: %w", err)
	}
	data, err := json.Marshal(listingFile{Fetched: listing.Fetched(), Games: toCachedGames(listing.Games())})
	if err != nil {
		return fmt.Errorf("cache encode: %w", err)
	}
	tmp, err := os.CreateTemp(c.dir, platform+".*.tmp")
	if err != nil {
		return fmt.Errorf("cache temporary file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cache temporary file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cache write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cache sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cache write: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("cache rename: %w", err)
	}
	return nil
}

func (c *Cache) path(platform string) (string, error) {
	if _, ok := rom.PlatformBySlug(platform); platform != "" && !ok {
		return "", fmt.Errorf("unknown cache platform %q", platform)
	}
	return filepath.Join(c.dir, platform+".json"), nil
}
