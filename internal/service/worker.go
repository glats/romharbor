package service

import (
	"context"
	"time"

	"app.ddd/internal/adapter"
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
