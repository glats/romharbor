package adapter

import (
	"context"
	"io"

	"app.ddd/internal/domain/rom"
)

type RomLibrary interface {
	Install(ctx context.Context, req rom.InstallRequest, progress func(downloaded, total int64)) (rom.InstallResult, error)
}

type RomGameBundle interface {
	Name() string
	WriteZIP(ctx context.Context, dst io.Writer) error
}

type RomGameInspector interface {
	InspectGame(ctx context.Context, job rom.Job) rom.GameReadiness
	PrepareGameBundle(ctx context.Context, job rom.Job) (RomGameBundle, error)
}
