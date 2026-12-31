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

	"github.com/joho/godotenv"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/common/logger"
	"app.ddd/internal/service"
)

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

	cfg, rollback, err := parseFlags(os.Args[1:], baseCfg, os.Stderr)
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
	err = run(ctx, cfg, rollback)
	stop()
	if err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func parseFlags(args []string, cfg config.Config, out io.Writer) (config.Config, bool, error) {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(out)
	database := fs.String("database", cfg.Database.Path, "SQLite database file; overrides DATABASE_PATH")
	rollback := fs.Bool("rollback", false, "roll back the last applied migration")
	if err := fs.Parse(args); err != nil {
		return config.Config{}, false, err
	}

	cfg.Database.Path = *database
	return cfg, *rollback, nil
}

func run(ctx context.Context, cfg config.Config, rollback bool) error {
	return service.RunMigration(ctx, func(ctx context.Context) error {
		if rollback {
			return sqlite.Rollback(ctx, cfg.Database.Path)
		}
		return sqlite.Migrate(ctx, cfg.Database.Path)
	})
}
