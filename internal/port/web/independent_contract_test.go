package web_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app.ddd/internal/adapter"
	"app.ddd/internal/adapter/romcache"
	"app.ddd/internal/adapter/romlistings"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
	"app.ddd/internal/port/web"
	"app.ddd/internal/service"
)

type independentSource struct{ calls atomic.Int32 }

func (*independentSource) Name() string        { return "synthetic" }
func (*independentSource) Platforms() []string { return nil }
func (s *independentSource) Search(context.Context, catalog.Query) ([]catalog.Game, error) {
	s.calls.Add(1)
	return []catalog.Game{
		catalog.NewGame(catalog.WithGameID("ok"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("Synthetic"), catalog.WithGameFiles([]catalog.File{catalog.NewFile(catalog.WithFileName("Synthetic.sfc"), catalog.WithFileSize(9))})),
		catalog.NewGame(catalog.WithGameID("nofile"), catalog.WithGamePlatform("snes"), catalog.WithGameTitle("No file")),
	}, nil
}

func (*independentSource) ResolvePlatform(_ context.Context, id string) (string, bool, error) {
	return "snes", id == "ok" || id == "nofile", nil
}

type independentLibrary struct {
	entered chan struct{}
	block   bool
}

func (l *independentLibrary) Install(ctx context.Context, _ install.InstallRequest, p func(int64, int64)) (install.InstallResult, error) {
	p(3, 15)
	if l.entered != nil {
		close(l.entered)
	}
	if l.block {
		<-ctx.Done()
		return install.InstallResult{}, ctx.Err()
	}
	return install.NewInstallResult("/synthetic/game.sfc", 15, false, false), nil
}

func independentRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestIndependentSecurityAndLifecycle(t *testing.T) {
	root := t.TempDir()
	neighbor := filepath.Join(root, "neighbor.json")
	original := []byte(`{"fetched":"2099-01-01T00:00:00Z","games":[{"ID":"secret"}]}`)
	if err := os.WriteFile(neighbor, original, 0o600); err != nil {
		t.Fatal(err)
	}
	cache := romcache.New(filepath.Join(root, "cache"))
	source := &independentSource{}
	jobs := newJobs(t)
	library := &independentLibrary{}
	listings := romlistings.NewListings([]adapter.RomSource{source}, cache, 0)
	downloads, runner := newDownloadsWithRunner(t, library, jobs, slog.New(slog.NewTextHandler(io.Discard, nil)))
	a := service.NewApp(listings, downloads, jobs)
	stop := func(ctx context.Context) error {
		queueErr := downloads.Shutdown(ctx)
		return errors.Join(queueErr, runner.Shutdown(ctx))
	}
	t.Cleanup(func() { _ = stop(context.Background()) })
	h := web.NewHandler(a)
	for _, platform := range []string{"../neighbor", "nested/../../neighbor", `..\neighbor`, "SNES", "snes ", "%2e%2e%2fneighbor", "unknown"} {
		for _, text := range []string{"", "Synthetic"} {
			w := independentRequest(h, "GET", "/api/games?"+url.Values{"platform": {platform}, "q": {text}}.Encode(), "")
			if w.Code != 400 || w.Body.String() != "{\"error\":\"unknown platform\"}\n" {
				t.Fatalf("%q/%q: %d %s", platform, text, w.Code, w.Body.String())
			}
			if _, err := cache.Load(platform); err == nil || err.Error() != "unknown cache platform "+strconvQuote(platform) {
				t.Fatalf("Load %q: %v", platform, err)
			}
			if err := cache.Store(platform, catalog.Listing{}); err == nil || err.Error() != "unknown cache platform "+strconvQuote(platform) {
				t.Fatalf("Store %q: %v", platform, err)
			}
			after, err := os.ReadFile(neighbor)
			if err != nil || sha256.Sum256(after) != sha256.Sum256(original) {
				t.Fatal("neighbor changed", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 {
				t.Fatal("rejection created files", entries, err)
			}
		}
	}
	if source.calls.Load() != 0 {
		t.Fatal("rejected requests reached source")
	}
	for _, platform := range []string{"", "snes"} {
		w := independentRequest(h, "GET", "/api/games?platform="+platform, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"ok"`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, c := range []struct {
		body   string
		status int
		want   string
	}{{`{"id":"missing"}`, 404, "{\"error\":\"game not found\"}\n"}, {`{"id":"nofile"}`, 400, "{\"error\":\"game has no file\"}\n"}, {`{`, 400, "{\"error\":\"invalid request body\"}\n"}} {
		w := independentRequest(h, "POST", "/api/download", c.body)
		if w.Code != c.status || w.Body.String() != c.want {
			t.Fatal(w.Code, w.Body.String())
		}
		if len(listJobs(t, jobs)) != 0 {
			t.Fatal("rejection stored job")
		}
	}
	type jobPayload struct {
		ID         string    `json:"id"`
		GameID     string    `json:"game_id"`
		Title      string    `json:"title"`
		Status     string    `json:"status"`
		Downloaded int64     `json:"downloaded"`
		Total      int64     `json:"total"`
		Error      string    `json:"error,omitempty"`
		Path       string    `json:"path,omitempty"`
		Started    time.Time `json:"started"`
		Finished   time.Time `json:"finished,omitempty"`
	}
	for i := 0; i < 30; i++ {
		w := independentRequest(h, "POST", "/api/download", `{"id":"ok"}`)
		var queued jobPayload
		if err := json.Unmarshal(w.Body.Bytes(), &queued); err != nil {
			t.Fatal(err)
		}
		inProgress := (queued.Status == "queued" || queued.Status == "running") && (queued.Total == 9 || queued.Total == 15) && queued.Finished.IsZero() && queued.Path == ""
		completed := queued.Status == "done" && queued.Total == 15 && queued.Downloaded == 3 && !queued.Finished.IsZero() && queued.Path == "/synthetic/game.sfc"
		if w.Code != 202 || queued.ID == "" || queued.Error != "" || (!inProgress && !completed) {
			t.Fatalf("snapshot: %d %+v", w.Code, queued)
		}
		deadline := time.Now().Add(time.Second)
		for {
			j := getJob(t, jobs, queued.ID)
			if j.Status() == install.JobDone {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("job never completed")
			}
			time.Sleep(time.Millisecond)
		}
		poll := independentRequest(h, "GET", "/api/job?id="+queued.ID, "")
		var done jobPayload
		_ = json.Unmarshal(poll.Body.Bytes(), &done)
		if done.Status != "done" || done.Total != 15 || done.Downloaded != 3 || done.Path != "/synthetic/game.sfc" {
			t.Fatal(poll.Body.String())
		}
	}
	if j := getJob(t, jobs, "1"); j.GameID() != "ok" {
		t.Fatal("rejections consumed IDs")
	}
	if err := stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	w := independentRequest(h, "POST", "/api/download", `{"id":"ok"}`)
	if w.Code != 503 || w.Body.String() != "{\"error\":\"service is shutting down\"}\n" || len(listJobs(t, jobs)) != 30 {
		t.Fatal(w.Code, w.Body.String())
	}
}
func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestIndependentShutdownCancellation(t *testing.T) {
	jobs := newJobs(t)
	library := &independentLibrary{entered: make(chan struct{}), block: true}
	listings := romlistings.NewListings([]adapter.RomSource{&independentSource{}}, romcache.New(t.TempDir()), 0)
	downloads, runner := newDownloadsWithRunner(t, library, jobs, slog.New(slog.NewTextHandler(io.Discard, nil)))
	a := service.NewApp(listings, downloads, jobs)
	stop := runner.Shutdown
	h := web.NewHandler(a)
	w := independentRequest(h, "POST", "/api/download", `{"id":"ok"}`)
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
	<-library.entered
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := stop(ctx); err != nil {
		t.Fatal(err)
	}
	j := getJob(t, jobs, "1")
	if j.Status() != install.JobQueued || j.ErrorMessage() != "" || !j.Finished().IsZero() || j.Total() != 9 {
		t.Fatal("an interrupted download must stay resumable", j)
	}
}
