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
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/config"
	"app.ddd/internal/adapter/romcache"
	"app.ddd/internal/adapter/romcovers"
	"app.ddd/internal/adapter/romdownloads"
	"app.ddd/internal/adapter/romfetch"
	"app.ddd/internal/adapter/romlibrary"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/adapter/romsource"
	"app.ddd/internal/adapter/sqlite"
	"app.ddd/internal/app"
	"app.ddd/internal/common/logger"
	"app.ddd/internal/common/trace"
	"app.ddd/internal/port/web"
	"app.ddd/internal/service"
)

const (
	shutdownTimeout = 30 * time.Second
	sourceTimeout   = time.Minute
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
	sources, err := buildSources(cfg.ROM.Sources)
	if err != nil {
		slog.Error("parse ROM sources", "sources", cfg.ROM.Sources, "error", err)
		os.Exit(1)
	}
	if len(sources) == 0 {
		slog.Error("no ROM sources enabled", "sources", cfg.ROM.Sources)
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
	sources := fs.String("sources", cfg.ROM.Sources, "comma separated ROM sources: archive.org, dlarchive, lolroms; overrides ROM_SOURCES")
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
	schemaReady, err := sqlite.SchemaReady(ctx, cfg.Database.Path)
	if err != nil {
		return fmt.Errorf("check database schema: %w", err)
	}
	if !schemaReady {
		return errors.New("database schema is not up to date; run cmd/migrate first")
	}

	db, err := sqlite.Open(ctx, cfg.Database.Path)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	sources, err := buildSources(cfg.ROM.Sources)
	if err != nil {
		return err
	}
	cache := romcache.New(cfg.ROM.Cache)
	jobs := sqlite.NewJobStore(db)
	covers := romcovers.New(filepath.Join(cfg.ROM.Cache, "covers"), romcovers.WithFetcher(romfetch.New(romfetch.NewClient(0))))
	listings := romlistings.NewListings(sources, cache, cfg.ROM.CacheTTL, romlistings.WithCoverURLResolver(covers))
	downloads := romdownloads.NewEnqueuer(jobs)
	application := service.NewApp(listings, downloads, jobs,
		service.WithCovers(covers),
		service.WithGameInspector(jobs, romlibrary.New(cfg.ROM.Library)),
	)
	stopDownloads := func() error {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		return downloads.Shutdown(shutdownCtx)
	}
	defer func() {
		if err := stopDownloads(); err != nil {
			slog.Error("stop the download queue", "error", err)
		}
	}()
	slog.Info("ROM sources ready", "sources", sourceNames(sources))

	listener, err := net.Listen("tcp", cfg.HTTP.Addr)
	if err != nil {
		return fmt.Errorf("listen on %q: %w", cfg.HTTP.Addr, err)
	}

	server := newHTTPServer(application)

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

	return stopDownloads()
}

func newHTTPServer(application *app.Application) *http.Server {
	return &http.Server{
		Handler:           withTraceID(web.NewHandler(application)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       2 * time.Minute,
	}
}

func withTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(trace.AttachTraceIDToContext(r.Context())))
	})
}

func sourceNames(sources []adapter.RomSource) []string {
	names := make([]string, 0, len(sources))
	for _, source := range sources {
		names = append(names, source.Name())
	}
	sort.Strings(names)
	return names
}

func buildSources(list string) ([]adapter.RomSource, error) {
	client := romfetch.NewClient(sourceTimeout)
	var sources []adapter.RomSource
	for _, name := range strings.Split(list, ",") {
		switch strings.TrimSpace(name) {
		case "":
			continue
		case "archive.org", "archiveorg":
			sources = append(sources, romsource.NewArchiveOrg(client))
		case "dlarchive":
			sources = append(sources, romsource.NewDlArchive(client))
		case "lolroms":
			sources = append(sources, romsource.NewLolRoms(client))
		default:
			return nil, errors.New("unknown source: " + name)
		}
	}
	return sources, nil
}
