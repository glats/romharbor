package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/romfetch"
	"app.ddd/internal/adapter/romlibrary"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/common/logger"
	"app.ddd/internal/service"
)

const shutdownTimeout = 30 * time.Second

func main() {
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Error("load .env", "error", err)
		os.Exit(1)
	}

	baseCfg, err := config.Parse()
	if err != nil {
		slog.Error("parse configuration", "error", err)
		os.Exit(1)
	}

	cfg, err := parseFlags(os.Args[1:], baseCfg, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		os.Exit(2)
	}
	if err := logger.Configure(cfg.Log.Level, cfg.Log.Pretty, os.Stderr); err != nil {
		slog.Error("parse LOG_LEVEL", "level", cfg.Log.Level, "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	err = run(ctx, cfg)
	stop()
	if err != nil {
		slog.Error("download worker stopped", "error", err)
		os.Exit(1)
	}
}

func parseFlags(args []string, cfg config.Config, out io.Writer) (config.Config, error) {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	fs.SetOutput(out)
	library := fs.String("library", cfg.ROM.Library, "ROM library root the downloads are written to; overrides ROM_LIBRARY_PATH")
	database := fs.String("database", cfg.Database.Path, "SQLite database file; overrides DATABASE_PATH")
	if err := fs.Parse(args); err != nil {
		return config.Config{}, err
	}

	cfg.ROM.Library = *library
	cfg.Database.Path = *database
	return cfg, nil
}

func policyFrom(jobs config.JobsConfig) romdownloads.Policy {
	policy := romdownloads.DefaultPolicy()
	policy.MaxAttempts = jobs.MaxAttempts
	policy.Retention = jobs.Retention
	policy.Timeout = jobs.Timeout
	policy.Backoff = romdownloads.DefaultBackoff(jobs.RetryDelay)

	return policy
}

// run claims the queued downloads and runs them until the context is done.
func run(ctx context.Context, cfg config.Config) error {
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
	defer func() { _ = db.Close() }()

	jobs := sqlite.NewJobStore(db)
	library := romlibrary.New(cfg.ROM.Library, romlibrary.WithFetcher(romfetch.New(nil)))
	runner := romdownloads.NewRunner(library, romdownloads.JobPorts{
		Worker:      jobs,
		Maintenance: jobs,
	}, policyFrom(cfg.Jobs))
	worker := service.NewWorker(runner, shutdownTimeout, func() {
		slog.Info("download worker ready", "library", cfg.ROM.Library)
	})
	return worker.Start(ctx)
}

// stopped reports a startup step that the shutdown interrupted: a cancelled
// context is a graceful stop, not a failure.
func stopped(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	return err
}
