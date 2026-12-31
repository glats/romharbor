package rom

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestPageReturnsTheRequestedSliceOfResults(t *testing.T) {
	games := []Game{NewGame(WithGameID("1")), NewGame(WithGameID("2")), NewGame(WithGameID("3"))}

	tests := []struct {
		name   string
		offset int
		limit  int
		want   []string
	}{
		{name: "without a limit every game is kept", want: []string{"1", "2", "3"}},
		{name: "the offset skips the first games", offset: 1, want: []string{"2", "3"}},
		{name: "the limit caps the games", limit: 2, want: []string{"1", "2"}},
		{name: "the offset and the limit are applied together", offset: 1, limit: 1, want: []string{"2"}},
		{name: "an offset past the last game returns nothing", offset: 5, want: []string{}},
		{name: "a negative offset is read as none", offset: -1, limit: 1, want: []string{"1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Page(games, tt.offset, tt.limit)
			ids := make([]string, 0, len(got))
			for _, game := range got {
				ids = append(ids, game.ID())
			}
			if !reflect.DeepEqual(ids, tt.want) {
				t.Errorf("Page(%d, %d) = %v, want %v", tt.offset, tt.limit, ids, tt.want)
			}
		})
	}
}

func TestJobStatusEnum(t *testing.T) {
	for _, s := range []JobStatus{JobQueued, JobRunning, JobDone, JobFailed} {
		if !s.IsValid() || s.IsZero() || s.String() == "" {
			t.Fatalf("expected valid job status, got %q", s)
		}
		parsed, err := JobStatusFromString(s.String())
		if err != nil || parsed != s {
			t.Fatalf("JobStatusFromString(%q) = (%v, %v), want (%v, nil)", s.String(), parsed, err, s)
		}
	}
	if !JobStatusUnknown.IsZero() || JobStatusUnknown.IsValid() {
		t.Fatalf("expected JobStatusUnknown to be zero and invalid")
	}
	for _, raw := range []string{"", "paused"} {
		if got, err := JobStatusFromString(raw); err == nil || !got.IsZero() {
			t.Fatalf("JobStatusFromString(%q) = (%v, %v), want zero and error", raw, got, err)
		}
	}
}

func TestValidateAggregates(t *testing.T) {
	validFile := NewFile(WithFileName("Chrono Trigger.sfc"), WithFileSize(1024), WithFileURL("https://example.test/ct.sfc"))
	validGame := NewGame(
		WithGameID("g1"),
		WithGamePlatform("snes"),
		WithGameTitle("Chrono Trigger"),
		WithGameSize(1024),
		WithGameFiles([]File{validFile}),
	)
	if err := validGame.Validate(); err != nil {
		t.Fatalf("valid game failed validation: %v", err)
	}

	for _, tc := range []struct {
		name string
		game Game
	}{
		{"blank id", NewGame(WithGamePlatform("snes"), WithGameTitle("A"))},
		{"blank platform", NewGame(WithGameID("1"), WithGameTitle("A"))},
		{"blank title", NewGame(WithGameID("1"), WithGamePlatform("snes"))},
		{"negative size", NewGame(WithGameID("1"), WithGamePlatform("snes"), WithGameTitle("A"), WithGameSize(-1))},
		{"blank file name", NewGame(WithGameID("1"), WithGamePlatform("snes"), WithGameTitle("A"), WithGameFiles([]File{NewFile()}))},
		{"negative file size", NewGame(WithGameID("1"), WithGamePlatform("snes"), WithGameTitle("A"), WithGameFiles([]File{NewFile(WithFileName("a.sfc"), WithFileSize(-1))}))},
	} {
		t.Run("game/"+tc.name, func(t *testing.T) {
			if err := tc.game.Validate(); !errors.Is(err, ErrInvalidGame) {
				t.Fatalf("err = %v, want ErrInvalidGame", err)
			}
		})
	}

	now := time.Unix(100, 0)
	validJob := NewJob(
		WithJobID("1"),
		WithJobGameID("g1"),
		WithJobStatus(JobRunning),
		WithJobDownloaded(50),
		WithJobTotal(100),
		WithJobStarted(now),
		WithJobFinished(now.Add(time.Second)),
	)
	if err := validJob.Validate(); err != nil {
		t.Fatalf("valid job failed validation: %v", err)
	}

	for _, tc := range []struct {
		name string
		job  Job
	}{
		{"blank id", NewJob(WithJobGameID("g1"), WithJobStatus(JobQueued))},
		{"blank game id", NewJob(WithJobID("1"), WithJobStatus(JobQueued))},
		{"invalid status", NewJob(WithJobID("1"), WithJobGameID("g1"), WithJobStatus(JobStatusUnknown))},
		{"negative downloaded", NewJob(WithJobID("1"), WithJobGameID("g1"), WithJobStatus(JobQueued), WithJobDownloaded(-1))},
		{"negative total", NewJob(WithJobID("1"), WithJobGameID("g1"), WithJobStatus(JobQueued), WithJobTotal(-1))},
		{"finished before started", NewJob(WithJobID("1"), WithJobGameID("g1"), WithJobStatus(JobDone), WithJobStarted(now), WithJobFinished(now.Add(-time.Second)))},
	} {
		t.Run("job/"+tc.name, func(t *testing.T) {
			if err := tc.job.Validate(); !errors.Is(err, ErrInvalidJob) {
				t.Fatalf("err = %v, want ErrInvalidJob", err)
			}
		})
	}

	snes, _ := PlatformBySlug("snes")
	validReq := NewInstallRequest(validGame, validFile, snes)
	if err := validReq.Validate(); err != nil {
		t.Fatalf("valid install request failed validation: %v", err)
	}

	for _, tc := range []struct {
		name string
		req  InstallRequest
	}{
		{"invalid game", NewInstallRequest(Game{}, validFile, snes)},
		{"blank file name", NewInstallRequest(validGame, NewFile(WithFileURL("https://example.test/a")), snes)},
		{"negative file size", NewInstallRequest(validGame, NewFile(WithFileName("a.sfc"), WithFileSize(-1), WithFileURL("https://example.test/a")), snes)},
		{"missing file url", NewInstallRequest(validGame, NewFile(WithFileName("a.sfc")), snes)},
		{"invalid platform", NewInstallRequest(validGame, validFile, Platform{})},
	} {
		t.Run("request/"+tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); !errors.Is(err, ErrInvalidInstallRequest) {
				t.Fatalf("err = %v, want ErrInvalidInstallRequest", err)
			}
		})
	}
}

func TestJobBehaviorMethods(t *testing.T) {
	for _, tc := range []struct {
		name   string
		job    Job
		active bool
		pct    int
		folder string
		isPSX  bool
	}{
		{"queued empty path", NewJob(WithJobStatus(JobQueued)), true, 0, "", false},
		{"running rounding 33", NewJob(WithJobStatus(JobRunning), WithJobDownloaded(1), WithJobTotal(3), WithJobPath("snes/game.sfc")), true, 33, "snes", false},
		{"running rounding 67", NewJob(WithJobStatus(JobRunning), WithJobDownloaded(2), WithJobTotal(3), WithJobPath("psx/game/game.m3u")), true, 67, "psx", true},
		{"running clamped low", NewJob(WithJobStatus(JobRunning), WithJobDownloaded(-5), WithJobTotal(10), WithJobPath("game.sfc")), true, 0, "", false},
		{"running clamped high", NewJob(WithJobStatus(JobRunning), WithJobDownloaded(20), WithJobTotal(10), WithJobPath("/game.sfc")), true, 100, "", false},
		{"done always 100", NewJob(WithJobStatus(JobDone), WithJobPath("psx/Game")), false, 100, "psx", true},
		{"failed inactive", NewJob(WithJobStatus(JobFailed), WithJobDownloaded(5), WithJobTotal(10)), false, 50, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.job.IsActive(); got != tc.active {
				t.Fatalf("IsActive() = %v, want %v", got, tc.active)
			}
			if got := tc.job.ProgressPercent(); got != tc.pct {
				t.Fatalf("ProgressPercent() = %d, want %d", got, tc.pct)
			}
			if got := tc.job.PlatformFolder(); got != tc.folder {
				t.Fatalf("PlatformFolder() = %q, want %q", got, tc.folder)
			}
			if got := tc.job.IsPlayStation(); got != tc.isPSX {
				t.Fatalf("IsPlayStation() = %v, want %v", got, tc.isPSX)
			}
		})
	}
}
