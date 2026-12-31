package romlibrary

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app.ddd/internal/adapter/romfetch"
	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

func TestAnInvalidInstallDoesNotWaitForTheGate(t *testing.T) {
	body := []byte("verified ROM")
	holding := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		close(holding)
		<-release
		_, _ = w.Write(body)
	})
	l, _ := newLibrary(t)
	valid := install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(
		catalog.WithFileName("Game.sfc"),
		catalog.WithFileSize(int64(len(body))),
		catalog.WithFileURL(srv.URL),
	), snesPlatform)
	done := make(chan error, 1)
	go func() {
		_, err := l.Install(context.Background(), valid, nil)
		done <- err
	}()
	<-holding

	tests := []struct {
		name string
		req  install.InstallRequest
		want string
	}{
		{
			name: "no download URL",
			req:  install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(catalog.WithFileName("Game.sfc")), snesPlatform),
			want: "has no download URL",
		},
		{
			name: "a file the platform refuses",
			req:  install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(catalog.WithFileName("Game.md"), catalog.WithFileURL(srv.URL)), snesPlatform),
			want: "is not a ROM",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			_, err := l.Install(ctx, tt.req, nil)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Install() error = %v, want one containing %q", err, tt.want)
			}
			select {
			case err := <-done:
				t.Fatalf("the install holding the gate ended early: %v", err)
			default:
			}
		})
	}

	releaseOnce.Do(func() { close(release) })
	if err := <-done; err != nil {
		t.Fatalf("Install() error = %v", err)
	}
}

func TestInstallRefusesAnEmptyLibraryRoot(t *testing.T) {
	l := &Library{}

	_, err := l.Install(context.Background(), install.NewInstallRequest(
		catalog.NewGame(),
		catalog.NewFile(catalog.WithFileName("Game.sfc"), catalog.WithFileURL("http://unused.invalid/game")),
		snesPlatform,
	), nil)

	if err == nil || !strings.Contains(err.Error(), "library root is not set") {
		t.Fatalf("Install() error = %v, want the empty root reported", err)
	}
}

func TestDistinctDestinationsInstallConcurrently(t *testing.T) {
	bothEntered := make(chan struct{})
	var entered atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if entered.Add(1) == 2 {
			close(bothEntered)
		}
		select {
		case <-bothEntered:
		case <-r.Context().Done():
		}
		_, _ = w.Write([]byte("rom"))
	})
	l, _ := newLibrary(t)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, name := range []string{"GameA.sfc", "GameB.sfc"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(
				catalog.WithFileName(name),
				catalog.WithFileSize(3),
				catalog.WithFileURL(srv.URL+"/"+name),
			), snesPlatform)
			_, err := l.Install(context.Background(), req, nil)
			errs <- err
		}()
	}

	select {
	case <-bothEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("distinct games did not install concurrently")
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Install() error = %v", err)
		}
	}
}

func TestSameDestinationSerializesAndRespectsContextCancellation(t *testing.T) {
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(releaseFirst) }) })

	var hits atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			close(firstEntered)
			<-releaseFirst
		}
		_, _ = w.Write([]byte("rom"))
	})
	l, _ := newLibrary(t)
	req := install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(
		catalog.WithFileName("Same.sfc"),
		catalog.WithFileSize(3),
		catalog.WithFileURL(srv.URL+"/Same.sfc"),
	), snesPlatform)

	firstDone := make(chan error, 1)
	go func() {
		_, err := l.Install(context.Background(), req, nil)
		firstDone <- err
	}()
	<-firstEntered

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := l.Install(ctx, req, nil)
	if err == nil {
		t.Fatal("expected second install on same destination to wait and cancel")
	}
	if hits.Load() != 1 {
		t.Fatalf("upstream hits = %d, want 1 while first holds destination lock", hits.Load())
	}

	releaseOnce.Do(func() { close(releaseFirst) })
	if err := <-firstDone; err != nil {
		t.Fatalf("first Install() error = %v", err)
	}
}

func TestMultiDiscReleaseSerializesUnderSharedGroupLock(t *testing.T) {
	psx, ok := catalog.PlatformBySlug("psx")
	if !ok {
		t.Fatal("psx platform missing")
	}
	var active, peak atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		cur := active.Add(1)
		for {
			prev := peak.Load()
			if cur <= prev || peak.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		active.Add(-1)
		_, _ = w.Write([]byte("disc"))
	})
	l, _ := newLibrary(t)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, name := range []string{"Driver 2 (USA) (Disc 1).chd", "Driver 2 (USA) (Disc 2).chd"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(
				catalog.WithFileName(name),
				catalog.WithFileSize(4),
				catalog.WithFileURL(srv.URL+"/"+name),
			), psx)
			_, err := l.Install(context.Background(), req, nil)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Install() error = %v", err)
		}
	}
	if peak.Load() != 1 {
		t.Fatalf("peak concurrent multi-disc installs = %d, want 1", peak.Load())
	}
}

func TestWithMaxConcurrentCapsParallelInstalls(t *testing.T) {
	var active, peak atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		cur := active.Add(1)
		for {
			prev := peak.Load()
			if cur <= prev || peak.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		active.Add(-1)
		_, _ = w.Write([]byte("rom"))
	})
	l := New(t.TempDir(), WithFetcher(romfetch.New(srv.Client())), WithMaxConcurrent(2))

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("Game%d.sfc", i)
			req := install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(
				catalog.WithFileName(name),
				catalog.WithFileSize(3),
				catalog.WithFileURL(srv.URL+"/"+name),
			), snesPlatform)
			_, err := l.Install(context.Background(), req, nil)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Install() error = %v", err)
		}
	}
	if peak.Load() > 2 {
		t.Fatalf("peak concurrent installs = %d, want <= 2", peak.Load())
	}
}
