package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"app.ddd/internal/adapter/config"
	"app.ddd/internal/app"
	"app.ddd/internal/common/logger"
	"app.ddd/internal/common/trace"
	"app.ddd/internal/port/web"
	"app.ddd/internal/service"
)

const (
	shutdownTimeout = 30 * time.Second
	writeTimeout    = 60 * time.Second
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
	if err := service.ValidateSources(cfg.ROM.Sources); err != nil {
		slog.Error("parse ROM sources", "sources", cfg.ROM.Sources, "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	err = run(ctx, cfg, func(addr net.Addr) {
		slog.Info("listening", "addr", addr.String(), "library", cfg.ROM.Library)
	})
	stop()
	if err != nil {
		slog.Error("web server stopped", "error", err)
		os.Exit(1)
	}
}

func parseFlags(args []string, cfg config.Config, out io.Writer) (config.Config, error) {
	fs := flag.NewFlagSet("web", flag.ContinueOnError)
	fs.SetOutput(out)
	listen := fs.String("listen", cfg.HTTP.Addr, "HTTP listen address; overrides HTTP_ADDR")
	library := fs.String("library", cfg.ROM.Library, "ROM library root the downloads are written to; overrides ROM_LIBRARY_PATH")
	cache := fs.String("cache", cfg.ROM.Cache, "directory holding the cached ROM listings; overrides ROM_CACHE_PATH")
	sources := fs.String("sources", cfg.ROM.Sources, "comma separated ROM sources: archive.org, dlarchive, homebrewhub, lolroms, retrobrews; overrides ROM_SOURCES")
	ttl := fs.Duration("ttl", cfg.ROM.CacheTTL, "how long a ROM listing stays fresh; overrides ROM_CACHE_TTL")
	if err := fs.Parse(args); err != nil {
		return config.Config{}, err
	}

	cfg.HTTP.Addr = *listen
	cfg.ROM.Library = *library
	cfg.ROM.Cache = *cache
	cfg.ROM.Sources = *sources
	cfg.ROM.CacheTTL = *ttl
	return cfg, nil
}

func run(ctx context.Context, cfg config.Config, ready func(net.Addr)) error {
	runtime, err := service.OpenWeb(ctx, cfg)
	if err != nil {
		return err
	}
	closeRuntime := func() error {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		return runtime.Close(shutdownCtx)
	}
	defer func() {
		if err := closeRuntime(); err != nil {
			slog.Error("stop the download queue", "error", err)
		}
	}()
	slog.Info("ROM sources ready", "sources", runtime.Sources)

	listener, err := net.Listen("tcp", cfg.HTTP.Addr)
	if err != nil {
		return fmt.Errorf("listen on %q: %w", cfg.HTTP.Addr, err)
	}

	server := newHTTPServer(runtime.App)

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	if ready != nil {
		ready(listener.Addr())
	}

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return closeRuntime()
}

func newHTTPServer(application *app.Application) *http.Server {
	return &http.Server{
		Handler:           withTraceID(web.NewHandler(application)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       2 * time.Minute,
	}
}

func withTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(trace.AttachTraceIDToContext(r.Context())))
	})
}
