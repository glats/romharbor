package service

import (
	"context"

	"app.ddd/internal/adapter/sqlite"
)

func RunMigration(ctx context.Context, dbPath string, rollback bool) error {
	if rollback {
		return sqlite.Rollback(ctx, dbPath)
	}
	return sqlite.Migrate(ctx, dbPath)
}
