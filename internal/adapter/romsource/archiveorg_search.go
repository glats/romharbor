package romsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"app.ddd/internal/adapter/romsource/archiveorgapi"
	"app.ddd/internal/domain/rom"
)

const (
	archiveOrgSearchRows    = 50
	archiveOrgSearchItems   = 24
	archiveOrgSearchWorkers = 6
)

var archiveOrgEmulators = map[string]string{
	"psx": "psx", "nes": "nes", "snes": "snes",
	"genesis": "genesis", "megadriv": "genesis", "megadrij": "genesis",
	"gba": "gba", "gbcolor": "gbc", "gameboy": "gb",
	"a2600": "atari2600", "n64": "n64", "nds": "nds",
}

var romanOfDigit = map[string]string{
	"2": "ii", "3": "iii", "4": "iv", "5": "v", "6": "vi", "7": "vii", "8": "viii", "9": "ix",
}

// ArchiveOrgSearch finds single-game Internet Archive items through the
// advanced search API, by the emulator archive.org runs them with.
type ArchiveOrgSearch struct {
	HTTPClient archiveorgapi.HttpRequestDoer
	BaseURL    string

	logger *slog.Logger
}

// NewArchiveOrgSearch returns the Internet Archive search source.
func NewArchiveOrgSearch(client archiveorgapi.HttpRequestDoer) *ArchiveOrgSearch {
	return &ArchiveOrgSearch{HTTPClient: client, BaseURL: "https://archive.org", logger: slog.Default()}
}

// Name identifies the source.
func (s *ArchiveOrgSearch) Name() string { return "archive.org-search" }

// SearchOnly reports that the source answers text queries only and has no
// platform listing.
func (s *ArchiveOrgSearch) SearchOnly() bool { return true }

// Platforms lists the platforms whose items the search can tell apart.
func (s *ArchiveOrgSearch) Platforms() []string {
	return slices.Compact(slices.Sorted(maps.Values(archiveOrgEmulators)))
}

func (s *ArchiveOrgSearch) emulatorsOf(slug string) []string {
	var out []string
	for emulator, mapped := range archiveOrgEmulators {
		if slug == "" || mapped == slug {
			out = append(out, emulator)
		}
	}
	slices.Sort(out)
	return out
}

func searchClause(words []string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		last := i == len(words)-1
		if roman, ok := romanOfDigit[w]; ok {
			parts[i] = "(" + w + " OR " + roman + ")"
			continue
		}
		if last {
			w += "*"
		}
		parts[i] = w
	}
	return strings.Join(parts, " AND ")
}

type searchHit struct {
	identifier string
	title      string
	slug       string
}

func (s *ArchiveOrgSearch) advancedSearch(ctx context.Context, q rom.Query, words []string, emulators []string) ([]searchHit, error) {
	if s.HTTPClient == nil {
		return nil, errors.New("no HTTP client is configured")
	}
	client, err := archiveorgapi.NewClient(s.BaseURL, archiveorgapi.WithHTTPClient(s.HTTPClient))
	if err != nil {
		return nil, err
	}
	rows, page := archiveOrgSearchRows, 1
	resp, err := client.AdvancedSearch(ctx, &archiveorgapi.AdvancedSearchParams{
		Q:      "mediatype:software AND emulator:(" + strings.Join(emulators, " OR ") + ") AND title:(" + searchClause(words) + ")",
		Fl:     []string{"identifier", "title", "emulator", "emulator_ext"},
		Rows:   &rows,
		Page:   &page,
		Output: archiveorgapi.Json,
	})
	if err != nil {
		return nil, fmt.Errorf("advancedsearch: %w", err)
	}
	if resp.StatusCode != 200 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("advancedsearch: %s", resp.Status)
	}
	resp.Body = boundBody(resp.Body, archiveOrgMaxMetadataBytes)
	forceJSONContentType(resp.Header)
	parsed, err := archiveorgapi.ParseAdvancedSearchResponse(resp)
	if err != nil {
		return nil, fmt.Errorf("advancedsearch: %w", err)
	}
	if parsed.JSON200 == nil || parsed.JSON200.Response == nil {
		return nil, errors.New("advancedsearch: response is not JSON")
	}
	var hits []searchHit
	for _, doc := range parsed.JSON200.Response.Docs {
		slug, ok := archiveOrgEmulators[firstText(doc.Emulator)]
		if !ok || (q.Platform != "" && slug != q.Platform) {
			continue
		}
		hits = append(hits, searchHit{identifier: doc.Identifier, title: firstText(doc.Title), slug: slug})
		if len(hits) == archiveOrgSearchItems {
			break
		}
	}
	return hits, nil
}

func metadataTitle(meta *archiveorgapi.ItemMetadata) string {
	var descriptor struct {
		Title json.RawMessage `json:"title"`
	}
	if err := json.Unmarshal(meta.Metadata, &descriptor); err != nil {
		return ""
	}
	return firstText(descriptor.Title)
}

func (s *ArchiveOrgSearch) itemGames(slug, identifier, docTitle string, meta *archiveorgapi.ItemMetadata) ([]rom.Game, error) {
	games, err := archiveGames(s.BaseURL, s.Name(), slug, identifier, meta, s.logger)
	if err != nil {
		return nil, err
	}
	itemTitle := docTitle
	if itemTitle == "" {
		itemTitle = metadataTitle(meta)
	}
	if itemTitle == "" {
		return games, nil
	}
	for i := range games {
		if len(games) == 1 {
			games[i].Title = itemTitle
		} else {
			games[i].Title = itemTitle + " - " + rom.CleanTitle(path.Base(games[i].Files[0].Name))
		}
		games[i].Region = rom.RegionOf(games[i].Title)
	}
	return games, nil
}

// Search returns the games of the items whose title matches the query.
func (s *ArchiveOrgSearch) Search(ctx context.Context, q rom.Query) ([]rom.Game, error) {
	words := rom.SearchWords(q.Text)
	if len(words) == 0 {
		return nil, nil
	}
	emulators := s.emulatorsOf(q.Platform)
	if len(emulators) == 0 {
		return nil, nil
	}
	hits, err := s.advancedSearch(ctx, q, words, emulators)
	if err != nil {
		return nil, err
	}

	results := make([][]rom.Game, len(hits))
	failures := make([]error, len(hits))
	semaphore := make(chan struct{}, archiveOrgSearchWorkers)
	var wg sync.WaitGroup
	for i, hit := range hits {
		wg.Add(1)
		semaphore <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-semaphore }()
			meta, err := fetchItemMetadata(ctx, s.HTTPClient, s.BaseURL, hit.identifier)
			if err != nil {
				failures[i] = err
				return
			}
			results[i], failures[i] = s.itemGames(hit.slug, hit.identifier, hit.title, meta)
		}()
	}
	wg.Wait()

	var games []rom.Game
	var firstFailure error
	failed := 0
	for i, hit := range hits {
		if failures[i] != nil {
			failed++
			if firstFailure == nil {
				firstFailure = failures[i]
			}
			s.logger.Error("archive.org search item skipped", "item", hit.identifier, "error", failures[i])
			continue
		}
		games = append(games, results[i]...)
	}
	if len(hits) > 0 && failed == len(hits) {
		return nil, firstFailure
	}
	return rom.Page(rom.FilterByTitle(games, q.Text), q.Offset, q.Limit), nil
}

// FetchGame returns the game of an archive.org game ID by reading its item.
func (s *ArchiveOrgSearch) FetchGame(ctx context.Context, id string) (rom.Game, bool, error) {
	rest, ok := strings.CutPrefix(id, "archive.org:")
	if !ok {
		return rom.Game{}, false, nil
	}
	item, _, _ := strings.Cut(rest, "/")
	meta, err := fetchItemMetadata(ctx, s.HTTPClient, s.BaseURL, item)
	if err != nil {
		return rom.Game{}, false, err
	}
	var descriptor struct {
		Emulator json.RawMessage `json:"emulator"`
	}
	if err := json.Unmarshal(meta.Metadata, &descriptor); err != nil {
		return rom.Game{}, false, nil
	}
	slug, ok := archiveOrgEmulators[firstText(descriptor.Emulator)]
	if !ok {
		return rom.Game{}, false, nil
	}
	games, err := s.itemGames(slug, item, "", meta)
	if err != nil {
		return rom.Game{}, false, err
	}
	for _, g := range games {
		if g.ID == id {
			return g, true, nil
		}
	}
	return rom.Game{}, false, nil
}
