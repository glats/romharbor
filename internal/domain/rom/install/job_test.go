package install

import (
	"errors"
	"testing"
	"time"

	"app.ddd/internal/domain/rom/catalog"
)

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

func TestValidateInstallAggregates(t *testing.T) {
	validFile := catalog.NewFile(catalog.WithFileName("Chrono Trigger.sfc"), catalog.WithFileSize(1024), catalog.WithFileURL("https://example.test/ct.sfc"))
	validGame := catalog.NewGame(
		catalog.WithGameID("g1"),
		catalog.WithGamePlatform("snes"),
		catalog.WithGameTitle("Chrono Trigger"),
		catalog.WithGameSize(1024),
		catalog.WithGameFiles([]catalog.File{validFile}),
	)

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

	snes, _ := catalog.PlatformBySlug("snes")
	validReq := NewInstallRequest(validGame, validFile, snes)
	if err := validReq.Validate(); err != nil {
		t.Fatalf("valid install request failed validation: %v", err)
	}

	for _, tc := range []struct {
		name string
		req  InstallRequest
	}{
		{"invalid game", NewInstallRequest(catalog.Game{}, validFile, snes)},
		{"blank file name", NewInstallRequest(validGame, catalog.NewFile(catalog.WithFileURL("https://example.test/a")), snes)},
		{"negative file size", NewInstallRequest(validGame, catalog.NewFile(catalog.WithFileName("a.sfc"), catalog.WithFileSize(-1), catalog.WithFileURL("https://example.test/a")), snes)},
		{"missing file url", NewInstallRequest(validGame, catalog.NewFile(catalog.WithFileName("a.sfc")), snes)},
		{"invalid platform", NewInstallRequest(validGame, validFile, catalog.Platform{})},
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
