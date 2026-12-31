package romlistings

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/domain/rom/catalog"
)

// DefaultSourceTimeout is the time one source may take to answer a query.
const DefaultSourceTimeout = 20 * time.Second

type registry struct {
	sources []adapter.RomSource
	timeout time.Duration
}

func newRegistry(sources []adapter.RomSource, timeout time.Duration) *registry {
	if timeout <= 0 {
		timeout = DefaultSourceTimeout
	}
	return &registry{sources: sources, timeout: timeout}
}

type sourceResult struct {
	name  string
	games []catalog.Game
	err   error
}

// search queries every source that serves the query in parallel, each one
// under its own timeout, and merges the answers in configuration order: the
// first configured source wins a duplicated game ID.
func (r *registry) search(ctx context.Context, q catalog.Query) (catalog.GamePage, error) {
	queried := r.queried(q)
	results := make([]sourceResult, len(queried))
	var wg sync.WaitGroup
	for index, source := range queried {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sourceCtx, cancel := context.WithTimeout(ctx, r.timeout)
			defer cancel()
			games, err := source.Search(sourceCtx, q)
			results[index] = sourceResult{name: source.Name(), games: games, err: err}
		}()
	}
	wg.Wait()

	var failedSources []string
	var lists [][]catalog.Game
	var errs []error
	for _, result := range results {
		if result.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", result.name, result.err))
			failedSources = append(failedSources, result.name)
			slog.Error("source search failed", "source", result.name, "error", result.err)
			continue
		}
		lists = append(lists, result.games)
	}
	page := catalog.NewGamePage(catalog.MergeGames(lists...), failedSources)
	if len(queried) > 0 && len(errs) == len(queried) {
		return page, errs[0]
	}
	return page, nil
}

// queried returns the sources that serve the query, in configuration order.
func (r *registry) queried(q catalog.Query) []adapter.RomSource {
	var out []adapter.RomSource
	for _, s := range r.sources {
		if !serves(s, q.Platform()) {
			continue
		}
		if !asked(s, q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// asked reports whether the source answers this kind of query: listing
// sources answer a query without text, search-only sources answer text, and a
// search-only source that browses the platform also answers without text.
func asked(s adapter.RomSource, q catalog.Query) bool {
	searchOnly, ok := s.(adapter.RomSearchOnlySource)
	if !ok || !searchOnly.SearchOnly() {
		return q.Text() == ""
	}
	if q.Text() != "" {
		return true
	}
	lister, ok := s.(adapter.RomPlatformLister)
	return ok && lister.Lists(q.Platform())
}

func serves(s adapter.RomSource, platform string) bool {
	plats := s.Platforms()
	if len(plats) == 0 {
		return true
	}
	for _, p := range plats {
		if p == platform {
			return true
		}
	}
	return false
}
