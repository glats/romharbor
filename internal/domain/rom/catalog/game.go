package catalog

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// File is one downloadable artifact of a game.
type File struct {
	name    string
	size    int64
	md5     string
	sha1    string
	sha256  string
	url     string
	archive bool
}

type FileOption func(*File)

func NewFile(opts ...FileOption) File {
	var f File
	for _, opt := range opts {
		opt(&f)
	}
	return f
}

func WithFileName(name string) FileOption {
	return func(f *File) { f.name = name }
}

func WithFileSize(size int64) FileOption {
	return func(f *File) { f.size = size }
}

func WithFileMD5(md5 string) FileOption {
	return func(f *File) { f.md5 = md5 }
}

func WithFileSHA1(sha1 string) FileOption {
	return func(f *File) { f.sha1 = sha1 }
}

func WithFileSHA256(sha256 string) FileOption {
	return func(f *File) { f.sha256 = sha256 }
}

func WithFileURL(url string) FileOption {
	return func(f *File) { f.url = url }
}

func WithFileArchive(archive bool) FileOption {
	return func(f *File) { f.archive = archive }
}

func (f File) Name() string   { return f.name }
func (f File) Size() int64    { return f.size }
func (f File) MD5() string    { return f.md5 }
func (f File) SHA1() string   { return f.sha1 }
func (f File) SHA256() string { return f.sha256 }
func (f File) URL() string    { return f.url }
func (f File) Archive() bool  { return f.archive }

// Game is one entry of the catalog.
type Game struct {
	id          string
	source      string
	platform    string
	title       string
	region      string
	size        int64
	cover       string
	screenshots []string
	pageURL     string
	files       []File
}

type GameOption func(*Game)

func NewGame(opts ...GameOption) Game {
	var g Game
	for _, opt := range opts {
		opt(&g)
	}
	return g
}

func WithGameID(id string) GameOption {
	return func(g *Game) { g.id = id }
}

func WithGameSource(source string) GameOption {
	return func(g *Game) { g.source = source }
}

func WithGamePlatform(platform string) GameOption {
	return func(g *Game) { g.platform = platform }
}

func WithGameTitle(title string) GameOption {
	return func(g *Game) { g.title = title }
}

func WithGameRegion(region string) GameOption {
	return func(g *Game) { g.region = region }
}

func WithGameSize(size int64) GameOption {
	return func(g *Game) { g.size = size }
}

func WithGameCover(cover string) GameOption {
	return func(g *Game) { g.cover = cover }
}

func WithGameScreenshots(screenshots []string) GameOption {
	return func(g *Game) { g.screenshots = slices.Clone(screenshots) }
}

func WithGamePageURL(pageURL string) GameOption {
	return func(g *Game) { g.pageURL = pageURL }
}

func WithGameFiles(files []File) GameOption {
	return func(g *Game) { g.files = slices.Clone(files) }
}

func (g Game) WithCover(cover string) Game {
	g.cover = cover
	return g
}

func (g Game) ID() string            { return g.id }
func (g Game) Source() string        { return g.source }
func (g Game) Platform() string      { return g.platform }
func (g Game) Title() string         { return g.title }
func (g Game) Region() string        { return g.region }
func (g Game) Size() int64           { return g.size }
func (g Game) Cover() string         { return g.cover }
func (g Game) Screenshots() []string { return slices.Clone(g.screenshots) }
func (g Game) PageURL() string       { return g.pageURL }
func (g Game) Files() []File         { return slices.Clone(g.files) }

func (g Game) Validate() error {
	if strings.TrimSpace(g.id) == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidGame)
	}
	if strings.TrimSpace(g.platform) == "" {
		return fmt.Errorf("%w: platform is required", ErrInvalidGame)
	}
	if strings.TrimSpace(g.title) == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidGame)
	}
	if g.size < 0 {
		return fmt.Errorf("%w: size must be non-negative", ErrInvalidGame)
	}
	for _, f := range g.files {
		if strings.TrimSpace(f.name) == "" {
			return fmt.Errorf("%w: file name is required", ErrInvalidGame)
		}
		if f.size < 0 {
			return fmt.Errorf("%w: file size must be non-negative", ErrInvalidGame)
		}
	}
	return nil
}

// Main returns the main file of the game.
func (g Game) Main() (File, bool) {
	if len(g.files) == 0 {
		return File{}, false
	}
	return g.files[0], true
}

// Query asks a source for games.
type Query struct {
	platform string
	text     string
	limit    int
	offset   int
}

type QueryOption func(*Query)

func NewQuery(opts ...QueryOption) Query {
	var q Query
	for _, opt := range opts {
		opt(&q)
	}
	return q
}

func WithQueryPlatform(platform string) QueryOption {
	return func(q *Query) { q.platform = platform }
}

func WithQueryText(text string) QueryOption {
	return func(q *Query) { q.text = text }
}

func WithQueryLimit(limit int) QueryOption {
	return func(q *Query) { q.limit = limit }
}

func WithQueryOffset(offset int) QueryOption {
	return func(q *Query) { q.offset = offset }
}

func (q Query) Platform() string { return q.platform }
func (q Query) Text() string     { return q.text }
func (q Query) Limit() int       { return q.limit }
func (q Query) Offset() int      { return q.offset }

// Listing is the games of one platform together with the time they were
// fetched from the sources.
type Listing struct {
	fetched time.Time
	games   []Game
}

func NewListing(fetched time.Time, games []Game) Listing {
	return Listing{fetched: fetched, games: slices.Clone(games)}
}

func (l Listing) Fetched() time.Time { return l.fetched }
func (l Listing) Games() []Game      { return slices.Clone(l.games) }

// GamePage is a page of games together with the names of the sources that did
// not answer the query.
type GamePage struct {
	games         []Game
	failedSources []string
}

func NewGamePage(games []Game, failedSources []string) GamePage {
	return GamePage{games: slices.Clone(games), failedSources: slices.Clone(failedSources)}
}

func (p GamePage) Games() []Game           { return slices.Clone(p.games) }
func (p GamePage) FailedSources() []string { return slices.Clone(p.failedSources) }

func Page(games []Game, offset, limit int) []Game {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(games) {
		return nil
	}
	games = games[offset:]
	if limit > 0 && len(games) > limit {
		games = games[:limit]
	}
	return slices.Clone(games)
}

// JobLease is the proof that a worker still owns a running job: it carries
// the deadline of the lease the worker holds, so a write from a worker whose
// lease was recovered, expired or claimed by somebody else is rejected.
