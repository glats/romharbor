package install

import (
	"fmt"
	"math"
	"strings"
	"time"

	"app.ddd/internal/domain/rom/catalog"
)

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
	game     catalog.Game
	file     catalog.File
	platform catalog.Platform
}

func NewInstallRequest(game catalog.Game, file catalog.File, platform catalog.Platform) InstallRequest {
	return InstallRequest{game: game, file: file, platform: platform}
}

func (r InstallRequest) Game() catalog.Game         { return r.game }
func (r InstallRequest) File() catalog.File         { return r.file }
func (r InstallRequest) Platform() catalog.Platform { return r.platform }

func (r InstallRequest) Validate() error {
	if err := r.game.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInstallRequest, err)
	}
	if strings.TrimSpace(r.file.Name()) == "" {
		return fmt.Errorf("%w: file name is required", ErrInvalidInstallRequest)
	}
	if r.file.Size() < 0 {
		return fmt.Errorf("%w: file size must be non-negative", ErrInvalidInstallRequest)
	}
	if strings.TrimSpace(r.file.URL()) == "" {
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
