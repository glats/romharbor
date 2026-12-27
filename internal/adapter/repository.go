package adapter

import (
	"context"
	"io"
	"time"

	"app.ddd/internal/domain/rom"
	"app.ddd/internal/domain/user"
)

type UserRepository interface {
	Create(ctx context.Context, u user.User) error
	Update(ctx context.Context, u user.User) error
	Delete(ctx context.Context, id string) error
	FindByID(ctx context.Context, id string) (user.User, error)
	FindByEmail(ctx context.Context, email string) (user.User, error)
	List(ctx context.Context) ([]user.User, error)
}

type RomSource interface {
	Name() string
	Platforms() []string
	Search(ctx context.Context, q rom.Query) ([]rom.Game, error)
}

// RomSearchOnlySource is a source that cannot list a platform: it answers text
// searches only, and is asked nothing else.
type RomSearchOnlySource interface {
	RomSource
	SearchOnly() bool
}

// RomPlatformLister is a search-only source that can still list the platforms
// whose index it browses, so those platforms are not empty without a search.
type RomPlatformLister interface {
	RomSearchOnlySource
	Lists(platform string) bool
}

// RomGameResolver is a source that can rebuild a game from its ID alone, so a
// game found by a search stays reachable after a restart.
type RomGameResolver interface {
	ResolveGame(id string) (rom.Game, bool)
}

type RomListingCache interface {
	Load(platform string) (rom.Listing, error)
	Store(platform string, listing rom.Listing) error
}

type RomLibrary interface {
	Install(ctx context.Context, req rom.InstallRequest, progress func(downloaded, total int64)) (rom.InstallResult, error)
}

type RomJobStore interface {
	Get(ctx context.Context, id string) (rom.Job, bool, error)
	List(ctx context.Context) ([]rom.Job, error)
}

// RomJobProducer enqueues the download jobs.
type RomJobProducer interface {
	Enqueue(ctx context.Context, req rom.InstallRequest) (rom.Job, error)
}

// RomJobWorker works on the jobs it claims and records their outcome.
type RomJobWorker interface {
	Claim(ctx context.Context, lease time.Duration) (rom.JobClaim, bool, error)
	Heartbeat(ctx context.Context, lease rom.JobLease, downloaded, total int64, duration time.Duration) (rom.JobLease, error)
	Complete(ctx context.Context, lease rom.JobLease, result rom.InstallResult) error
	Retry(ctx context.Context, lease rom.JobLease, cause error, runAt time.Time) error
	Fail(ctx context.Context, lease rom.JobLease, cause error) error
	Release(ctx context.Context, lease rom.JobLease) error
}

// RomJobMaintenance requeues the abandoned jobs and prunes the finished ones.
type RomJobMaintenance interface {
	Recover(ctx context.Context) (int, error)
	Prune(ctx context.Context, finishedBefore time.Time) (int, error)
}

type RomListings interface {
	PlatformCounts(ctx context.Context) ([]rom.PlatformCount, error)
	ObtainPlatformListing(ctx context.Context, platform string) (rom.GamePage, error)
	SearchSources(ctx context.Context, text, platform string) (rom.GamePage, error)
	Game(ctx context.Context, id string) (rom.Game, bool, error)
}

type RomDownloads interface {
	Start(ctx context.Context, req rom.InstallRequest) (rom.Job, error)
}

type RomCovers interface {
	Cover(ctx context.Context, platform, title string) (rom.Cover, error)
}

type RomCoverURLResolver interface {
	CoverURL(platform rom.Platform, title string) string
}

type RomGameBundle interface {
	Name() string
	WriteZIP(ctx context.Context, dst io.Writer) error
}

type RomGameInspector interface {
	InspectGame(ctx context.Context, job rom.Job) rom.GameReadiness
	PrepareGameBundle(ctx context.Context, job rom.Job) (RomGameBundle, error)
}

type RomDownloadRunner interface {
	Resume(ctx context.Context) error
	Shutdown(ctx context.Context) error
}

type RomFetchStream interface {
	io.ReadCloser
	IsPartial() bool
	ContentLength() int64
	RangeHeader() string
	EntityValidator() string
}

type RomFetcher interface {
	Fetch(ctx context.Context, rawURL string, offset int64, ifRange string) (RomFetchStream, error)
}

type HTTPStatusError interface {
	error
	HTTPStatusCode() int
}

type InvalidURLError interface {
	error
	IsInvalidURL() bool
}

type RangeNotSatisfiableError interface {
	error
	IsRangeNotSatisfiable() bool
}
