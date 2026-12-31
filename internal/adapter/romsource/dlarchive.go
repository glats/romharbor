package romsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romsource/dlarchiveapi"
	"app.ddd/internal/domain/rom/catalog"
	"golang.org/x/sync/singleflight"
)

var (
	_ adapter.RomSource           = (*DlArchive)(nil)
	_ adapter.RomPlatformResolver = (*DlArchive)(nil)
)

const dlArchiveMaxResponseBytes = 8 << 20

const dlArchiveIDPrefix = "dlarchive:"

// DlArchive serves games from the dlarchive index, a JSON listing of a
// personal file host that groups ROMs by platform folder.
type DlArchive struct {
	HTTPClient dlarchiveapi.HttpRequestDoer
	BaseURL    string
	// TTL is how long the index stays cached in memory.
	TTL time.Duration

	mu      sync.Mutex
	index   []dlarchiveapi.DlArchiveItem
	fetched time.Time

	flights singleflight.Group
}

type DlArchiveOption func(*DlArchive)

func WithDlArchiveBaseURL(baseURL string) DlArchiveOption {
	return func(d *DlArchive) { d.BaseURL = baseURL }
}

func WithDlArchiveTTL(ttl time.Duration) DlArchiveOption {
	return func(d *DlArchive) { d.TTL = ttl }
}

// NewDlArchive returns the dlarchive source.
func NewDlArchive(client dlarchiveapi.HttpRequestDoer, options ...DlArchiveOption) *DlArchive {
	d := &DlArchive{
		HTTPClient: client,
		BaseURL:    "https://uptobox.dlarchive.my.id",
		TTL:        12 * time.Hour,
	}
	for _, option := range options {
		option(d)
	}
	return d
}

// Name identifies the source.
func (d *DlArchive) Name() string { return "dlarchive" }

// Platforms lists the platforms the index folders cover.
func (d *DlArchive) Platforms() []string {
	out := make([]string, 0, len(dlArchiveFolders))
	for slug := range dlArchiveFolders {
		out = append(out, slug)
	}
	return out
}

// dlArchiveFolders maps a platform slug to the folder tokens that hold it.
var dlArchiveFolders = map[string][]string{
	"nes":     {"Nintendo_Nes", "Nintendo_Entertainment_System", "Nes"},
	"snes":    {"Super_Nintendo", "Super_Nintendo_Entertainment_System", "Snes"},
	"gb":      {"Gameboy", "Game_Boy"},
	"gbc":     {"Gameboy_Color", "Game_Boy_Color"},
	"gba":     {"Gameboy_Advance", "Game_Boy_Advance"},
	"genesis": {"Sega_Mega_Drive", "Mega_Drive", "Genesis", "Sega_Genesis"},
	"n64":     {"Nintendo_64", "Nintend_64"},
	"nds":     {"Nintendo_DS", "Nds", "Nintendo_DS_Lite"},
	"psx":     {"Playstation", "Playstation_1"},
	"ps2":     {"Playstation_2", "Ps2"},
	"psp":     {"Playstation_Portable", "Psp"},
	"switch":  {"Game_ROMS", "Nintendo_Switch", "Switch"},
}

// dlArchiveFolderPlatform returns the platform of a folder, by its last
// segment, and whether the folder holds a game at all.
func dlArchiveFolderPlatform(folder string) (string, bool) {
	segments := strings.Split(folder, "/")
	last := strings.ToLower(segments[len(segments)-1])
	for slug, tokens := range dlArchiveFolders {
		for _, token := range tokens {
			if strings.EqualFold(last, token) {
				return slug, true
			}
		}
	}
	return "", false
}

// Search returns the games of a platform that match the query.
func (d *DlArchive) Search(ctx context.Context, q catalog.Query) ([]catalog.Game, error) {
	index, err := d.items(ctx)
	if err != nil {
		return nil, err
	}

	var games []catalog.Game
	for _, item := range index {
		slug, ok := dlArchiveFolderPlatform(item.Folder)
		if !ok || (q.Platform() != "" && slug != q.Platform()) {
			continue
		}
		title := catalog.CleanTitle(item.Filename)
		games = append(games, catalog.NewGame(
			catalog.WithGameID(dlArchiveIDPrefix+item.Id),
			catalog.WithGameSource("dlarchive"),
			catalog.WithGamePlatform(slug),
			catalog.WithGameTitle(title),
			catalog.WithGameRegion(catalog.RegionOf(title)),
			catalog.WithGameSize(item.Size),
			catalog.WithGamePageURL(d.BaseURL+"/?id="+url.QueryEscape(item.Id)),
			catalog.WithGameFiles([]catalog.File{catalog.NewFile(
				catalog.WithFileName(item.Filename),
				catalog.WithFileSize(item.Size),
				catalog.WithFileURL(item.DownloadUrl),
				catalog.WithFileArchive(catalog.IsArchive(item.Filename)),
			)}),
		))
	}
	return catalog.Page(catalog.FilterByTitle(games, q.Text()), q.Offset(), q.Limit()), nil
}

// items returns the index, fetching it when it is missing or stale.
func (d *DlArchive) items(ctx context.Context) ([]dlarchiveapi.DlArchiveItem, error) {
	if index, ok := d.cachedItems(); ok {
		return index, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ch := d.flights.DoChan("index", func() (any, error) {
		return d.fetchItems(ctx)
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.([]dlarchiveapi.DlArchiveItem), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d *DlArchive) cachedItems() ([]dlarchiveapi.DlArchiveItem, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.index != nil && time.Since(d.fetched) < d.TTL {
		return d.index, true
	}
	return nil, false
}

func (d *DlArchive) fetchItems(ctx context.Context) ([]dlarchiveapi.DlArchiveItem, error) {
	if index, ok := d.cachedItems(); ok {
		return index, nil
	}

	var (
		items  []dlarchiveapi.DlArchiveItem
		offset int
	)
	for {
		limit := 200
		params := &dlarchiveapi.FilesApiParams{Action: dlarchiveapi.List, Limit: &limit, Offset: &offset}
		body, err := d.filesAPI(ctx, params)
		if err != nil {
			return nil, err
		}
		page, err := body.AsDlArchiveListResponse()
		if err != nil {
			return nil, fmt.Errorf("dlarchive: %s: %w", params.Action, err)
		}
		refused, err := dlArchivePageRefused(body)
		if err != nil {
			return nil, fmt.Errorf("dlarchive: %s: %w", params.Action, err)
		}
		if refused {
			return nil, fmt.Errorf("dlarchive: %s: the provider answered ok=false", params.Action)
		}
		items = append(items, page.Items...)
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			break
		}
	}
	if len(items) == 0 {
		return items, nil
	}
	d.mu.Lock()
	d.index = items
	d.fetched = time.Now()
	d.mu.Unlock()
	return items, nil
}

func dlArchivePageRefused(body *dlarchiveapi.FilesApi200JSONResponseBody) (bool, error) {
	raw, err := body.MarshalJSON()
	if err != nil {
		return false, err
	}
	var page struct {
		Ok *bool `json:"ok"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return false, err
	}
	return page.Ok != nil && !*page.Ok, nil
}

func (d *DlArchive) ResolvePlatform(ctx context.Context, id string) (string, bool, error) {
	itemID, ok := strings.CutPrefix(id, dlArchiveIDPrefix)
	if !ok {
		return "", false, nil
	}
	index, err := d.items(ctx)
	if err != nil {
		return "", false, err
	}
	for _, item := range index {
		if item.Id != itemID {
			continue
		}
		platform, ok := dlArchiveFolderPlatform(item.Folder)
		return platform, ok, nil
	}
	return "", false, nil
}

// FileURL resolves the direct download URL of an item.
func (d *DlArchive) FileURL(ctx context.Context, id string) (string, error) {
	params := &dlarchiveapi.FilesApiParams{Action: dlarchiveapi.FileUrl, Id: &id}
	body, err := d.filesAPI(ctx, params)
	if err != nil {
		return "", err
	}
	answer, err := body.AsDlArchiveFileURLResponse()
	if err != nil {
		return "", fmt.Errorf("dlarchive: %s: %w", params.Action, err)
	}
	failure, err := body.AsDlArchiveErrorResponse()
	if err != nil {
		return "", fmt.Errorf("dlarchive: %s: %w", params.Action, err)
	}
	if !bool(failure.Ok) || answer.Url == "" {
		return "", fmt.Errorf("dlarchive: no download URL for %s", id)
	}
	return answer.Url, nil
}

func (d *DlArchive) filesAPI(ctx context.Context, params *dlarchiveapi.FilesApiParams) (*dlarchiveapi.FilesApi200JSONResponseBody, error) {
	if d.HTTPClient == nil {
		return nil, errors.New("dlarchive: no HTTP client is configured")
	}
	client, err := dlarchiveapi.NewClient(
		d.BaseURL,
		dlarchiveapi.WithHTTPClient(d.HTTPClient),
		dlarchiveapi.WithHeaders(map[string]string{"Accept": "application/json"}),
	)
	if err != nil {
		return nil, fmt.Errorf("dlarchive: %s: %w", params.Action, err)
	}
	resp, err := client.FilesApi(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("dlarchive: %s: %w", params.Action, err)
	}
	if resp.StatusCode != 200 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("dlarchive: %s: %s", params.Action, resp.Status)
	}
	resp.Body = boundBody(resp.Body, dlArchiveMaxResponseBytes)
	forceJSONContentType(resp.Header)
	parsed, err := dlarchiveapi.ParseFilesApiResponse(resp)
	if err != nil {
		return nil, fmt.Errorf("dlarchive: %s: %w", params.Action, err)
	}
	if parsed.JSON200 == nil {
		return nil, fmt.Errorf("dlarchive: %s: response is not JSON", params.Action)
	}
	return parsed.JSON200, nil
}
