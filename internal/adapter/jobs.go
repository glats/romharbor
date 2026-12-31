package adapter

import (
	"context"
	"time"

	"app.ddd/internal/domain/rom/install"
)

type RomJobStore interface {
	Get(ctx context.Context, id string) (install.Job, bool, error)
	List(ctx context.Context) ([]install.Job, error)
}

// RomJobProducer enqueues the download jobs.
type RomJobProducer interface {
	Enqueue(ctx context.Context, req install.InstallRequest) (install.Job, error)
}

// RomJobWorker works on the jobs it claims and records their outcome.
type RomJobWorker interface {
	Claim(ctx context.Context, lease time.Duration) (install.JobClaim, bool, error)
	Heartbeat(ctx context.Context, lease install.JobLease, downloaded, total int64, duration time.Duration) (install.JobLease, error)
	Complete(ctx context.Context, lease install.JobLease, result install.InstallResult) error
	Retry(ctx context.Context, lease install.JobLease, cause error, runAt time.Time) error
	Fail(ctx context.Context, lease install.JobLease, cause error) error
	Release(ctx context.Context, lease install.JobLease) error
}

// RomJobMaintenance requeues the abandoned jobs and prunes the finished ones.
type RomJobMaintenance interface {
	Recover(ctx context.Context) (int, error)
	Prune(ctx context.Context, finishedBefore time.Time) (int, error)
}

type RomDownloads interface {
	Start(ctx context.Context, req install.InstallRequest) (install.Job, error)
}

type RomDownloadRunner interface {
	Resume(ctx context.Context) error
	Shutdown(ctx context.Context) error
}
