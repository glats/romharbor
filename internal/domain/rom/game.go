package rom

import (
	"fmt"
	"math"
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

type JobStatus struct {
	slug string
}

var (
	JobStatusUnknown = JobStatus{}
	JobQueued        = JobStatus{slug: "queued"}
	JobRunning       = JobStatus{slug: "running"}
	JobDone          = JobStatus{slug: "done"}
	JobFailed        = JobStatus{slug: "failed"}
)

func JobStatusFromString(raw string) (JobStatus, error) {
	switch raw {
	case JobQueued.slug:
		return JobQueued, nil
	case JobRunning.slug:
		return JobRunning, nil
	case JobDone.slug:
		return JobDone, nil
	case JobFailed.slug:
		return JobFailed, nil
	default:
		return JobStatusUnknown, fmt.Errorf("%w: status %q is invalid", ErrInvalidJob, raw)
	}
}

func (s JobStatus) String() string { return s.slug }
func (s JobStatus) IsZero() bool   { return s == JobStatusUnknown }
func (s JobStatus) IsValid() bool  { return !s.IsZero() }

// Job is one running or finished download.
type Job struct {
	id           string
	gameID       string
	title        string
	status       JobStatus
	downloaded   int64
	total        int64
	errorMessage string
	path         string
	started      time.Time
	finished     time.Time
}

type JobOption func(*Job)

func NewJob(opts ...JobOption) Job {
	var j Job
	for _, opt := range opts {
		opt(&j)
	}
	return j
}

func WithJobID(id string) JobOption {
	return func(j *Job) { j.id = id }
}

func WithJobGameID(gameID string) JobOption {
	return func(j *Job) { j.gameID = gameID }
}

func WithJobTitle(title string) JobOption {
	return func(j *Job) { j.title = title }
}

func WithJobStatus(status JobStatus) JobOption {
	return func(j *Job) { j.status = status }
}

func WithJobDownloaded(downloaded int64) JobOption {
	return func(j *Job) { j.downloaded = downloaded }
}

func WithJobTotal(total int64) JobOption {
	return func(j *Job) { j.total = total }
}

func WithJobErrorMessage(errorMessage string) JobOption {
	return func(j *Job) { j.errorMessage = errorMessage }
}

func WithJobPath(path string) JobOption {
	return func(j *Job) { j.path = path }
}

func WithJobStarted(started time.Time) JobOption {
	return func(j *Job) { j.started = started }
}

func WithJobFinished(finished time.Time) JobOption {
	return func(j *Job) { j.finished = finished }
}

func (j Job) ID() string           { return j.id }
func (j Job) GameID() string       { return j.gameID }
func (j Job) Title() string        { return j.title }
func (j Job) Status() JobStatus    { return j.status }
func (j Job) Downloaded() int64    { return j.downloaded }
func (j Job) Total() int64         { return j.total }
func (j Job) ErrorMessage() string { return j.errorMessage }
func (j Job) Path() string         { return j.path }
func (j Job) Started() time.Time   { return j.started }
func (j Job) Finished() time.Time  { return j.finished }

func (j Job) IsActive() bool {
	return j.status == JobQueued || j.status == JobRunning
}

func (j Job) ProgressPercent() int {
	if j.status == JobDone {
		return 100
	}
	if j.total <= 0 {
		return 0
	}
	percent := int(math.Round(float64(j.downloaded) / float64(j.total) * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func (j Job) PlatformFolder() string {
	folder, _, found := strings.Cut(j.path, "/")
	if !found || folder == "" {
		return ""
	}
	return folder
}

func (j Job) IsPlayStation() bool {
	return j.PlatformFolder() == "psx"
}

func (j Job) Validate() error {
	if strings.TrimSpace(j.id) == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidJob)
	}
	if strings.TrimSpace(j.gameID) == "" {
		return fmt.Errorf("%w: game id is required", ErrInvalidJob)
	}
	if !j.status.IsValid() {
		return fmt.Errorf("%w: status %q is invalid", ErrInvalidJob, j.status)
	}
	if j.downloaded < 0 || j.total < 0 {
		return fmt.Errorf("%w: byte counts must be non-negative", ErrInvalidJob)
	}
	if !j.started.IsZero() && !j.finished.IsZero() && j.finished.Before(j.started) {
		return fmt.Errorf("%w: finished time precedes started time", ErrInvalidJob)
	}
	return nil
}

// InstallRequest describes one download into the library.
type InstallRequest struct {
	game     Game
	file     File
	platform Platform
}

func NewInstallRequest(game Game, file File, platform Platform) InstallRequest {
	return InstallRequest{game: game, file: file, platform: platform}
}

func (r InstallRequest) Game() Game         { return r.game }
func (r InstallRequest) File() File         { return r.file }
func (r InstallRequest) Platform() Platform { return r.platform }

func (r InstallRequest) Validate() error {
	if err := r.game.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
	}
	if strings.TrimSpace(r.file.name) == "" {
		return fmt.Errorf("%w: file name is required", ErrInvalidInstallRequest)
	}
	if r.file.size < 0 {
		return fmt.Errorf("%w: file size must be non-negative", ErrInvalidInstallRequest)
	}
	if strings.TrimSpace(r.file.url) == "" {
		return fmt.Errorf("%w: file url is required", ErrInvalidInstallRequest)
	}
	if _, err := r.platform.Destination(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
	}
	return nil
}

// InstallResult reports what was installed.
type InstallResult struct {
	path      string
	size      int64
	skipped   bool
	extracted bool
}

func NewInstallResult(path string, size int64, skipped, extracted bool) InstallResult {
	return InstallResult{path: path, size: size, skipped: skipped, extracted: extracted}
}

func (r InstallResult) WithPath(path string) InstallResult {
	r.path = path
	return r
}

func (r InstallResult) Path() string    { return r.path }
func (r InstallResult) Size() int64     { return r.size }
func (r InstallResult) Skipped() bool   { return r.skipped }
func (r InstallResult) Extracted() bool { return r.extracted }

// Page returns the requested slice of results.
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
type JobLease struct {
	jobID string
	until time.Time
}

func NewJobLease(jobID string, until time.Time) JobLease {
	return JobLease{jobID: jobID, until: until}
}

func (l JobLease) JobID() string    { return l.jobID }
func (l JobLease) Until() time.Time { return l.until }

// JobClaim is a queued job a worker took ownership of, with the lease that
// proves the ownership.
type JobClaim struct {
	job     Job
	request InstallRequest
	attempt int
	lease   JobLease
}

func NewJobClaim(job Job, request InstallRequest, attempt int, lease JobLease) JobClaim {
	return JobClaim{job: job, request: request, attempt: attempt, lease: lease}
}

func (c JobClaim) Job() Job                { return c.job }
func (c JobClaim) Request() InstallRequest { return c.request }
func (c JobClaim) Attempt() int            { return c.attempt }
func (c JobClaim) Lease() JobLease         { return c.lease }
