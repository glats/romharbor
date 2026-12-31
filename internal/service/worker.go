package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/romfetch"
	"app.ddd/internal/adapter/romlibrary"
	"app.ddd/internal/adapter/sqlite"
)

type Worker struct {
	runner          adapter.RomDownloadRunner
	shutdownTimeout time.Duration
	onReady         func()
}

func NewWorker(runner adapter.RomDownloadRunner, shutdownTimeout time.Duration, onReady func()) *Worker {
	return &Worker{
		runner:          runner,
		shutdownTimeout: shutdownTimeout,
		onReady:         onReady,
	}
}

func (w *Worker) Start(ctx context.Context) error {
	if err := w.runner.Resume(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	if w.onReady != nil {
		w.onReady()
	}
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.shutdownTimeout)
	defer cancel()
	return w.runner.Shutdown(shutdownCtx)
}

func WorkerPolicy(jobs config.JobsConfig) romdownloads.Policy {
	policy := romdownloads.DefaultPolicy()
	policy.MaxAttempts = jobs.MaxAttempts
	policy.Retention = jobs.Retention
	policy.Timeout = jobs.Timeout
	policy.Backoff = romdownloads.DefaultBackoff(jobs.RetryDelay)
	return policy
}

func RunWorker(ctx context.Context, cfg config.Config, shutdownTimeout time.Duration, onReady func()) error {
	if err := ctx.Err(); err != nil {
		return nil
	}
	schemaReady, err := sqlite.SchemaReady(ctx, cfg.Database.Path)
	if err != nil {
		return stopped(ctx, err)
	}
	if !schemaReady {
		return stopped(ctx, errors.New("database schema is not up to date; run cmd/migrate first"))
	}

	db, err := sqlite.Open(ctx, cfg.Database.Path)
	if err != nil {
		return stopped(ctx, err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			slog.Warn("close worker database", "error", closeErr)
		}
	}()

	jobs := sqlite.NewJobStore(db)
	library := romlibrary.New(cfg.ROM.Library, romlibrary.WithFetcher(romfetch.New(nil)))
	runner := romdownloads.NewRunner(library, romdownloads.JobPorts{
		Worker:      jobs,
		Maintenance: jobs,
	}, WorkerPolicy(cfg.Jobs))
	return NewWorker(runner, shutdownTimeout, onReady).Start(ctx)
}

func stopped(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	return err
}
