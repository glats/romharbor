package romsource

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romsource/retrobrewsapi"
	"app.ddd/internal/domain/rom/catalog"
)

var (
	_ adapter.RomSource           = (*RetroBrews)(nil)
	_ adapter.RomPlatformResolver = (*RetroBrews)(nil)
)

const (
	retroBrewsName             = "retrobrews"
	retroBrewsIDPrefix         = retroBrewsName + ":"
	retroBrewsMaxResponseBytes = 4 << 20
)

// RetroBrewsRepository is one repository of the collection at a fixed commit.
type RetroBrewsRepository struct {
	Name   string
	Commit string
	// Missing names the ROMs the game list declares but the commit lacks.
	Missing []string
}

// RetroBrews serves the homebrew games of the RetroBrews collection, which
// keeps one GitHub repository per platform with a game list next to the ROMs.
type RetroBrews struct {
	HTTPClient retrobrewsapi.HttpRequestDoer
	BaseURL    string
	// Repositories maps a platform slug to the repository that holds it.
	Repositories map[string]RetroBrewsRepository
}

type RetroBrewsOption func(*RetroBrews)

func WithRetroBrewsBaseURL(baseURL string) RetroBrewsOption {
	return func(r *RetroBrews) { r.BaseURL = baseURL }
}

func WithRetroBrewsRepositories(repositories map[string]RetroBrewsRepository) RetroBrewsOption {
	return func(r *RetroBrews) { r.Repositories = repositories }
}

// NewRetroBrews returns the RetroBrews source with the reviewed commits.
func NewRetroBrews(client retrobrewsapi.HttpRequestDoer, options ...RetroBrewsOption) *RetroBrews {
	r := &RetroBrews{
		HTTPClient: client,
		BaseURL:    "https://raw.githubusercontent.com",
		Repositories: map[string]RetroBrewsRepository{
			"nes":       {Name: "nes-games", Commit: "d20061bf9917e8bb8b947d4dba8c59372f5762a0"},
			"snes":      {Name: "snes-games", Commit: "2329cb432b4cad13aa6a9d2ad0699c771780b378"},
			"genesis":   {Name: "md-games", Commit: "69799854cb357a252ff5eda173381feb5e81aac5", Missing: []string{"leovigildosmurcianconspiracy.bin"}},
			"gba":       {Name: "gba-games", Commit: "add86969f1a7a3b9534822a9a015d05ed20a0dcf", Missing: []string{"lemmings.gba"}},
			"gbc":       {Name: "gbc-games", Commit: "a23861c19f1b4d1eeea129879f3a30b709f1f48f"},
			"atari2600": {Name: "atari2600-games", Commit: "0e16f397027ebb5d3be204c90efff169419ba5f8"},
		},
	}
	for _, option := range options {
		option(r)
	}
	return r
}

// Name identifies the source.
func (r *RetroBrews) Name() string { return retroBrewsName }

// Platforms lists the platforms the repositories cover.
func (r *RetroBrews) Platforms() []string {
	return slices.Sorted(maps.Keys(r.Repositories))
}

// ResolvePlatform reads the platform from a game ID.
func (r *RetroBrews) ResolvePlatform(_ context.Context, id string) (string, bool, error) {
	rest, ok := strings.CutPrefix(id, retroBrewsIDPrefix)
	if !ok {
		return "", false, nil
	}
	slug, _, _ := strings.Cut(rest, "/")
	if _, known := r.Repositories[slug]; !known {
		return "", false, nil
	}
	return slug, true, nil
}

// Search returns the games that match the query.
func (r *RetroBrews) Search(ctx context.Context, q catalog.Query) ([]catalog.Game, error) {
	slugs := []string{q.Platform()}
	if q.Platform() == "" {
		slugs = r.Platforms()
	}
	var games []catalog.Game
	for _, slug := range slugs {
		found, err := r.platformGames(ctx, slug)
		if err != nil {
			return nil, fmt.Errorf("retrobrews %s: %w", slug, err)
		}
		games = append(games, found...)
	}
	games = catalog.FilterByTitle(games, q.Text())
	catalog.SortByTitle(games)
	return catalog.Page(games, q.Offset(), q.Limit()), nil
}

// retroBrewsGame is one entry of an EmulationStation game list.
type retroBrewsGame struct {
	Path string `xml:"path"`
	Name string `xml:"name"`
}

func (r *RetroBrews) platformGames(ctx context.Context, slug string) ([]catalog.Game, error) {
	platform, ok := catalog.PlatformBySlug(slug)
	repository, served := r.Repositories[slug]
	if !ok || !served {
		return nil, fmt.Errorf("unknown platform %q", slug)
	}
	entries, err := r.gameList(ctx, repository)
	if err != nil {
		return nil, err
	}

	var games []catalog.Game
	skipped := 0
	for _, entry := range entries {
		game, ok := r.gameOf(platform, repository, entry)
		if !ok {
			skipped++
			continue
		}
		games = append(games, game)
	}
	// The game lists carry no license field, so every game counts as undeclared.
	slog.Info("retrobrews platform listed", "platform", slug,
		"games", len(games), "without_license", len(games), "without_rom", skipped)
	return games, nil
}

func (r *RetroBrews) gameList(ctx context.Context, repository RetroBrewsRepository) ([]retroBrewsGame, error) {
	if r.HTTPClient == nil {
		return nil, errors.New("no HTTP client is configured")
	}
	client, err := retrobrewsapi.NewClient(r.BaseURL, retrobrewsapi.WithHTTPClient(r.HTTPClient))
	if err != nil {
		return nil, err
	}
	resp, err := client.GetGameList(ctx, repository.Name, repository.Commit)
	if err != nil {
		return nil, fmt.Errorf("game list: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("game list: %s", resp.Status)
	}
	var list struct {
		XMLName xml.Name         `xml:"gameList"`
		Games   []retroBrewsGame `xml:"game"`
	}
	if err := xml.NewDecoder(boundBody(resp.Body, retroBrewsMaxResponseBytes)).Decode(&list); err != nil {
		return nil, fmt.Errorf("decode game list: %w", err)
	}
	return list.Games, nil
}

func (r *RetroBrews) gameOf(platform catalog.Platform, repository RetroBrewsRepository, entry retroBrewsGame) (catalog.Game, bool) {
	// Paths are relative to the repository root, written as ./name or /name.
	published := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(entry.Path), "."), "/")
	ext := cartridgeExtension(platform.Slug(), published)
	if !catalog.IsPlainName(published) || !platform.Accepts(ext) || slices.Contains(repository.Missing, published) {
		return catalog.Game{}, false
	}
	base := strings.TrimSuffix(published, path.Ext(published))
	title := strings.TrimSpace(entry.Name)
	if title == "" {
		title = base
	}
	fileURL := strings.Join([]string{
		strings.TrimRight(r.BaseURL, "/"), "retrobrews", repository.Name, repository.Commit, url.PathEscape(published),
	}, "/")
	return catalog.NewGame(
		catalog.WithGameID(retroBrewsIDPrefix+platform.Slug()+"/"+published),
		catalog.WithGameSource(retroBrewsName),
		catalog.WithGamePlatform(platform.Slug()),
		catalog.WithGameTitle(title),
		catalog.WithGamePageURL("https://github.com/retrobrews/"+repository.Name),
		catalog.WithGameFiles([]catalog.File{catalog.NewFile(
			catalog.WithFileName(base+ext),
			catalog.WithFileURL(fileURL),
		)}),
	), true
}
