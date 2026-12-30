package service

import "context"

func RunMigration(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}
