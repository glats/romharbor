package query

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"app.ddd/internal/adapter"
	"app.ddd/internal/common/decorator"
	"app.ddd/internal/domain/rom"
)

const globalSearchWorkers = 6

// SearchAllGames asks every platform for the games that match a text.
type SearchAllGames struct {
	// Text is the free text search.
	Text string
	// Limit caps the games of every platform.
	Limit int
}

// SearchAllGamesHandler answers a global search.
type SearchAllGamesHandler decorator.QueryHandler[SearchAllGames, SearchAllGamesResult]

// PlatformGames holds the games a global search found for one platform.
type PlatformGames struct {
	// Platform is the system the games belong to.
	Platform rom.Platform
	// Games are the games that matched the text.
	Games []rom.Game
	// Total counts the matches before Limit.
	Total int
	// FailedSources are the names of the sources that did not answer.
	FailedSources []string
}

// SearchAllGamesResult groups the games a global search found by platform.
type SearchAllGamesResult struct {
	// Platforms holds one group per platform that found a game, in the order
	// of the catalog.
	Platforms []PlatformGames
	// FailedPlatforms holds the platforms whose listing could not be obtained.
	FailedPlatforms []string
	// FailedSources names the search sources that did not answer.
	FailedSources []string
}

type searchAllGamesQuery struct {
	listings adapter.RomListings
}

// NewSearchAllGamesHandler returns the handler of a global search.
func NewSearchAllGamesHandler(listings adapter.RomListings, metric decorator.MetricsClient) SearchAllGamesHandler {
	return decorator.ApplyQueryDecorators[SearchAllGames, SearchAllGamesResult](searchAllGamesQuery{listings: listings}, metric)
}

// Handle searches every platform and groups the matches by platform.
//
// The search reads the listing of every platform, at most globalSearchWorkers
// at a time, and asks the searching sources once for all platforms. It keeps
// the games whose title matches the text. A platform that fails does not stop
// the search: it is reported apart, with the sources that failed, the way
// SearchGames reports them. The search fails only when no game was found and a
// platform failed.
func (q searchAllGamesQuery) Handle(ctx context.Context, query SearchAllGames) (SearchAllGamesResult, error) {
	result := SearchAllGamesResult{Platforms: []PlatformGames{}}
	if query.Text == "" {
		return result, nil
	}
	platforms := rom.Platforms()

	var wg sync.WaitGroup
	var searched rom.GamePage
	wg.Go(func() {
		searched, _ = q.listings.SearchSources(ctx, query.Text, "")
	})
	pages := make([]rom.GamePage, len(platforms))
	errs := make([]error, len(platforms))
	semaphore := make(chan struct{}, globalSearchWorkers)
	for i, platform := range platforms {
		semaphore <- struct{}{}
		wg.Go(func() {
			defer func() { <-semaphore }()
			pages[i], errs[i] = q.listings.ObtainPlatformListing(ctx, platform.Slug)
		})
	}
	wg.Wait()

	bySlug := map[string][]rom.Game{}
	for _, game := range searched.Games {
		if _, ok := rom.PlatformBySlug(game.Platform); ok {
			bySlug[game.Platform] = append(bySlug[game.Platform], game)
		}
	}

	var failures []error
	matched := 0
	for i, platform := range platforms {
		page := pages[i]
		if errs[i] != nil {
			failures = append(failures, fmt.Errorf("%s: %w", platform.Slug, errs[i]))
			result.FailedPlatforms = append(result.FailedPlatforms, platform.Slug)
			page = rom.GamePage{}
		}
		matches := rom.FilterByTitle(rom.MergeGames(page.Games, bySlug[platform.Slug]), query.Text)
		matches = rom.PreferCompatible(rom.CollapseMirrors(matches), platform)
		rom.RankByRelevance(matches, query.Text)
		matched += len(matches)
		if len(matches) == 0 && len(page.FailedSources) == 0 {
			continue
		}
		result.Platforms = append(result.Platforms, PlatformGames{
			Platform:      platform,
			Games:         rom.Page(matches, 0, query.Limit),
			Total:         len(matches),
			FailedSources: page.FailedSources,
		})
	}
	result.FailedSources = searched.FailedSources
	if matched == 0 && len(failures) > 0 {
		return SearchAllGamesResult{}, errors.Join(failures...)
	}
	return result, nil
}
