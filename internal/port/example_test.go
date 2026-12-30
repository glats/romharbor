package port_test

import (
	"context"
	"fmt"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/port"
	"app.ddd/internal/service"
)

type stubDownloadRunner struct{}

var _ adapter.RomDownloadRunner = (*stubDownloadRunner)(nil)

func (*stubDownloadRunner) Resume(context.Context) error { return nil }

func (*stubDownloadRunner) Shutdown(context.Context) error { return nil }

func Example_workerJob() {
	var job port.Job = service.NewWorker(&stubDownloadRunner{}, time.Second, func() {
		fmt.Println("worker ready")
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := job.Start(ctx); err != nil {
		fmt.Println(err)
	}

	// Output: worker ready
}
