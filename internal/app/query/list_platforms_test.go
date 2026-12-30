package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app.ddd/internal/common/metric"
	"app.ddd/internal/domain/rom"
)

type recordingMetrics struct {
	keys []string
}

func (r *recordingMetrics) Inc(key string, _ int) {
	r.keys = append(r.keys, key)
}

func TestListPlatformsCountsEachPlatformListing(t *testing.T) {
	platforms, err := NewListPlatformsHandler(newListings(
		rom.NewGame(rom.WithGameID("1"), rom.WithGamePlatform("snes"), rom.WithGameTitle("Zelda")),
		rom.NewGame(rom.WithGameID("2"), rom.WithGamePlatform("snes"), rom.WithGameTitle("Mario")),
	), metric.NoOp{}).Handle(context.Background(), ListPlatforms{})

	require.NoError(t, err)
	counts := map[string]int{}
	for _, p := range platforms {
		counts[p.Platform().Slug()] = p.Count()
	}
	assert.Equal(t, 2, counts["snes"])
	assert.Len(t, platforms, len(rom.Platforms()))
}

func TestCatalogQueriesReportDecoratorMetrics(t *testing.T) {
	ctx := context.Background()
	listings := newListings(rom.NewGame(rom.WithGameID("1"), rom.WithGamePlatform("snes"), rom.WithGameTitle("Zelda")))
	jobs := fakeJobs{jobs: []rom.Job{rom.NewJob(rom.WithJobID("1"))}}
	metrics := &recordingMetrics{}

	calls := map[string]func() error{
		"queries.listplatforms.success": func() error {
			_, err := NewListPlatformsHandler(listings, metrics).Handle(ctx, ListPlatforms{})
			return err
		},
		"queries.browseplatformgames.success": func() error {
			_, err := NewBrowsePlatformGamesHandler(listings, metrics).Handle(ctx, BrowsePlatformGames{Platform: "snes", Limit: 1})
			return err
		},
		"queries.searchgames.success": func() error {
			_, err := NewSearchGamesHandler(listings, metrics).Handle(ctx, SearchGames{Text: "zelda", Platform: "snes", Limit: 1})
			return err
		},
		"queries.searchallgames.success": func() error {
			_, err := NewSearchAllGamesHandler(listings, metrics).Handle(ctx, SearchAllGames{Text: "zelda", Limit: 1})
			return err
		},
		"queries.obtaingame.success": func() error {
			_, err := NewObtainGameHandler(listings, metrics).Handle(ctx, ObtainGame{ID: "1"})
			return err
		},
		"queries.listjobs.success": func() error {
			_, err := NewListJobsHandler(jobs, metrics).Handle(ctx, ListJobs{})
			return err
		},
		"queries.obtainjob.success": func() error {
			_, err := NewObtainJobHandler(jobs, metrics).Handle(ctx, ObtainJob{ID: "1"})
			return err
		},
	}
	for key, call := range calls {
		require.NoError(t, call(), key)
		assert.Contains(t, metrics.keys, key)
	}
}
