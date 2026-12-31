package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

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
)

const sourceTimeout = time.Minute

type WebRuntime struct {
	App       *app.Application
	Sources   []string
	closeOnce sync.Once
	closeErr  error
	closeFn   func(context.Context) error
}

func (r *WebRuntime) Close(ctx context.Context) error {
	r.closeOnce.Do(func() {
		if r.closeFn != nil {
			r.closeErr = r.closeFn(ctx)
		}
	})
	return r.closeErr
}

func ValidateSources(list string) error {
	sources, err := buildSources(list)
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return errors.New("no ROM sources enabled")
	}
	return nil
}

func OpenWeb(ctx context.Context, cfg config.Config) (*WebRuntime, error) {
	schemaReady, err := sqlite.SchemaReady(ctx, cfg.Database.Path)
	if err != nil {
		return nil, fmt.Errorf("check database schema: %w", err)
	}
	if !schemaReady {
		return nil, errors.New("database schema is not up to date; run cmd/migrate first")
	}

	sources, err := buildSources(cfg.ROM.Sources)
	if err != nil {
		return nil, err
	}

	db, err := sqlite.Open(ctx, cfg.Database.Path)
	if err != nil {
		return nil, err
	}

	cache := romcache.New(cfg.ROM.Cache)
	jobs := sqlite.NewJobStore(db)
	covers := romcovers.New(filepath.Join(cfg.ROM.Cache, "covers"), romcovers.WithFetcher(romfetch.New(romfetch.NewClient(0))))
	listings := romlistings.NewListings(sources, cache, cfg.ROM.CacheTTL, romlistings.WithCoverURLResolver(covers))
	downloads := romdownloads.NewEnqueuer(jobs)
	application := NewApp(listings, downloads, jobs,
		WithCovers(covers),
		WithGameInspector(romlibrary.New(cfg.ROM.Library)),
	)

	return &WebRuntime{
		App:     application,
		Sources: sourceNames(sources),
		closeFn: func(shutdownCtx context.Context) error {
			return errors.Join(downloads.Shutdown(shutdownCtx), covers.Shutdown(shutdownCtx), db.Close())
		},
	}, nil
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
		case "homebrewhub":
			sources = append(sources, romsource.NewHomebrewHub(client))
		case "lolroms":
			sources = append(sources, romsource.NewLolRoms(client))
		case "retrobrews":
			sources = append(sources, romsource.NewRetroBrews(client))
		default:
			return nil, errors.New("unknown source: " + name)
		}
	}
	return sources, nil
}
