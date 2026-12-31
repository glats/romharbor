package rom

import (
	"errors"
	"testing"
	"time"
)

func TestDefensiveSliceCopies(t *testing.T) {
	psx, ok := PlatformBySlug("psx")
	if !ok {
		t.Fatal("psx platform missing")
	}
	origExt := psx.Extensions()[0]
	origCore := psx.Cores()[0]
	origQuery := psx.Queries()[0]

	exts := psx.Extensions()
	exts[0] = ".mutated"
	cores := psx.Cores()
	cores[0] = "mutated"
	queries := psx.Queries()
	queries[0] = "mutated"

	all := Platforms()
	all[0] = Platform{}

	psxAgain, ok := PlatformBySlug("psx")
	if !ok {
		t.Fatal("psx platform missing")
	}
	if psxAgain.Extensions()[0] != origExt || psxAgain.Cores()[0] != origCore || psxAgain.Queries()[0] != origQuery {
		t.Fatalf("global platform mutated: ext=%q core=%q query=%q", psxAgain.Extensions()[0], psxAgain.Cores()[0], psxAgain.Queries()[0])
	}

	inCores := []string{"core1"}
	inExts := []string{".sfc"}
	inQueries := []string{"SNES"}
	p := NewPlatform(WithPlatformCores(inCores), WithPlatformExtensions(inExts), WithPlatformQueries(inQueries))
	inCores[0] = "changed"
	inExts[0] = ".changed"
	inQueries[0] = "changed"
	if p.Cores()[0] != "core1" || p.Extensions()[0] != ".sfc" || p.Queries()[0] != "SNES" {
		t.Fatalf("platform mutated via input slices: %+v", p)
	}

	rawCover := []byte{1, 2, 3}
	cover := NewCover(rawCover, "image/png")
	rawCover[0] = 9
	gotCover := cover.Data()
	gotCover[1] = 9
	if cover.Data()[0] != 1 || cover.Data()[1] != 2 {
		t.Fatalf("cover data mutated: %v", cover.Data())
	}

	inLabels := []string{LabelGood}
	compat := NewCompatibility(true, inLabels)
	inLabels[0] = LabelHack
	gotLabels := compat.Labels()
	gotLabels[0] = LabelDemo
	if compat.Labels()[0] != LabelGood {
		t.Fatalf("compatibility labels mutated: %v", compat.Labels())
	}

	inScreens := []string{"s1.png"}
	inFiles := []File{NewFile(WithFileName("game.sfc"))}
	game := NewGame(WithGameScreenshots(inScreens), WithGameFiles(inFiles))
	inScreens[0] = "mutated"
	inFiles[0] = NewFile(WithFileName("mutated.sfc"))
	gotScreens := game.Screenshots()
	gotScreens[0] = "mutated2"
	gotFiles := game.Files()
	gotFiles[0] = NewFile(WithFileName("mutated2.sfc"))
	if game.Screenshots()[0] != "s1.png" || game.Files()[0].Name() != "game.sfc" {
		t.Fatalf("game slices mutated: %v %v", game.Screenshots(), game.Files())
	}

	inListing := []Game{NewGame(WithGameID("g1"))}
	listing := NewListing(time.Unix(10, 0), inListing)
	inListing[0] = NewGame(WithGameID("mutated"))
	gotListing := listing.Games()
	gotListing[0] = NewGame(WithGameID("mutated2"))
	if listing.Games()[0].ID() != "g1" {
		t.Fatalf("listing games mutated: %v", listing.Games())
	}

	inFailed := []string{"src1"}
	page := NewGamePage([]Game{NewGame(WithGameID("g1"))}, inFailed)
	inFailed[0] = "mutated"
	gotFailed := page.FailedSources()
	gotFailed[0] = "mutated2"
	if page.FailedSources()[0] != "src1" {
		t.Fatalf("game page failed sources mutated: %v", page.FailedSources())
	}

	pagedSrc := []Game{NewGame(WithGameID("1")), NewGame(WithGameID("2"))}
	paged := Page(pagedSrc, 0, 1)
	paged[0] = NewGame(WithGameID("mutated"))
	if pagedSrc[0].ID() != "1" {
		t.Fatalf("Page mutated source slice: %v", pagedSrc)
	}

	readinessFiles := []string{"psx/a.cue"}
	missingFiles := []string{"psx/a.bin"}
	missingDiscs := []int{2}
	compatList := []DestinationCompatibility{NewDestinationCompatibility("knulli", "format_supported", "ok", "ev", false)}
	readiness := NewGameReadiness(
		WithReadinessFiles(readinessFiles),
		WithReadinessMissingFiles(missingFiles),
		WithReadinessMissingDiscs(missingDiscs),
		WithReadinessCompatibility(compatList),
	)
	readinessFiles[0] = "mutated"
	missingFiles[0] = "mutated"
	missingDiscs[0] = 99
	compatList[0] = DestinationCompatibility{}
	if readiness.Files()[0] != "psx/a.cue" || readiness.MissingFiles()[0] != "psx/a.bin" || readiness.MissingDiscs()[0] != 2 || readiness.Compatibility()[0].Destination() != "knulli" {
		t.Fatalf("readiness slices mutated: %+v", readiness)
	}
}

func TestStatusEnums(t *testing.T) {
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

	for _, s := range []ReadinessStatus{ReadinessComplete, ReadinessIncomplete, ReadinessUnknown} {
		if !s.IsValid() || s.IsZero() || s.String() == "" {
			t.Fatalf("expected valid readiness status, got %q", s)
		}
		parsed, err := ReadinessStatusFromString(s.String())
		if err != nil || parsed != s {
			t.Fatalf("ReadinessStatusFromString(%q) = (%v, %v), want (%v, nil)", s.String(), parsed, err, s)
		}
	}
	if !ReadinessStatusUnknown.IsZero() || ReadinessStatusUnknown.IsValid() {
		t.Fatalf("expected ReadinessStatusUnknown to be zero and invalid")
	}
	for _, raw := range []string{"", "ready"} {
		if got, err := ReadinessStatusFromString(raw); err == nil || !got.IsZero() {
			t.Fatalf("ReadinessStatusFromString(%q) = (%v, %v), want zero and error", raw, got, err)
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
