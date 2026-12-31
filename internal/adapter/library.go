package adapter

import (
	"context"
	"io"

	"app.ddd/internal/domain/rom/compatibility"
	"app.ddd/internal/domain/rom/install"
)

type RomLibrary interface {
	Install(ctx context.Context, req install.InstallRequest, progress func(downloaded, total int64)) (install.InstallResult, error)
}

type RomGameBundle interface {
	Name() string
	WriteZIP(ctx context.Context, dst io.Writer) error
}

type RomGameInspector interface {
	InspectGame(ctx context.Context, job install.Job) compatibility.GameReadiness
	PrepareGameBundle(ctx context.Context, job install.Job) (RomGameBundle, error)
}
