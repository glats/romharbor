package romsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app.ddd/internal/domain/rom/catalog"
)

const homebrewHubContract = "../../../contract/openapi/homebrewhub.yaml"

func homebrewHubServer(t *testing.T, requests *atomic.Int64, pages ...string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		query := r.URL.Query()
		if r.URL.Path != "/api/search" || query.Get("sort") != "slug" || query.Get("order") != "asc" || query.Get("typetag") != "game" {
			t.Errorf("unexpected request %s", r.URL)
		}
		for i, entries := range pages {
			if query.Get("page") != fmt.Sprint(i+1) {
				continue
			}
			if entries == "" {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			_, _ = fmt.Fprintf(w, `{"results": 1, "page_total": %d, "entries": [%s]}`, len(pages), entries)
			return
		}
		t.Errorf("unexpected page %q", query.Get("page"))
	}))
	t.Cleanup(server.Close)
	return server
}

func homebrewHubEntry(slug, title, files string) string {
	return fmt.Sprintf(`{"slug": %q, "title": %q, "basepath": "database-gb", "license": null, "files": [%s]}`, slug, title, files)
}

func TestHomebrewHubListsEveryPage(t *testing.T) {
	logs := captureLogs(t)
	var requests atomic.Int64
	server := homebrewHubServer(t, &requests,
		homebrewHubEntry("zeta", "Zeta", `{"filename": "notes.pdf"}, {"filename": "release.zip"}, {"filename": "files/Zeta #1.cgb", "playable": true, "default": true}`),
		homebrewHubEntry("alpha", "Alpha", `{"filename": "old.gbc"}, {"filename": "alpha.gbc", "playable": true, "default": null}`),
		homebrewHubEntry("empty", "Empty", "")+","+homebrewHubEntry("escape", "Escape", `{"filename": "../escape.gbc", "playable": true}`),
	)
	source := NewHomebrewHub(server.Client(), WithHomebrewHubBaseURL(server.URL))

	games, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gbc")))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(games) != 2 || games[0].Title() != "Alpha" || games[1].Title() != "Zeta" {
		t.Fatalf("games = %+v, want Alpha and Zeta", games)
	}
	if got := games[0].Files()[0].URL(); got != server.URL+"/static/database-gb/entries/alpha/alpha.gbc" {
		t.Errorf("alpha url = %q", got)
	}
	zeta := games[1]
	if zeta.ID() != "homebrewhub:gbc/zeta" || zeta.Source() != "homebrewhub" || zeta.Platform() != "gbc" {
		t.Errorf("zeta = %+v", zeta)
	}
	file := zeta.Files()[0]
	if file.Name() != "zeta.gbc" || file.Archive() {
		t.Errorf("zeta file = %+v, want the .cgb ROM installed as zeta.gbc", file)
	}
	if file.URL() != server.URL+"/static/database-gb/entries/zeta/files/Zeta%20%231.cgb" {
		t.Errorf("zeta url = %q", file.URL())
	}
	if logLines(logs.String(), "platform=gbc", "games=2", "without_license=2", "without_rom=2") != 1 {
		t.Errorf("logs = %s", logs.String())
	}
}

func TestHomebrewHubFailsThePlatformWhenAPageFails(t *testing.T) {
	var requests atomic.Int64
	entry := homebrewHubEntry("alpha", "Alpha", `{"filename": "alpha.gb", "playable": true}`)
	server := homebrewHubServer(t, &requests, entry, "", entry)
	source := NewHomebrewHub(server.Client(), WithHomebrewHubBaseURL(server.URL))

	games, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gb")))
	if err == nil || !strings.Contains(err.Error(), "page 2: 502") {
		t.Fatalf("games = %+v, err = %v, want the failure of page 2", games, err)
	}
}

func TestHomebrewHubRejectsUnusablePages(t *testing.T) {
	cases := map[string]string{
		"page count": `{"results": 1, "page_total": 1000000, "entries": []}`,
		"no pages":   `{}`,
		"not JSON":   `<html></html>`,
		"too large":  `{"title": "` + strings.Repeat("a", homebrewHubMaxResponseBytes) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			source := NewHomebrewHub(server.Client(), WithHomebrewHubBaseURL(server.URL))
			if games, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gb"))); err == nil {
				t.Fatalf("games = %+v, want an error", games)
			}
		})
	}
}

func TestHomebrewHubCachesAPlatformForItsTTL(t *testing.T) {
	entry := homebrewHubEntry("alpha", "Alpha", `{"filename": "alpha.gb", "playable": true}`)
	for ttl, want := range map[time.Duration]int64{time.Hour: 1, 0: 2} {
		var requests atomic.Int64
		server := homebrewHubServer(t, &requests, entry)
		source := NewHomebrewHub(server.Client(), WithHomebrewHubBaseURL(server.URL), WithHomebrewHubTTL(ttl))
		for range 2 {
			if _, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gb"))); err != nil {
				t.Fatalf("search: %v", err)
			}
		}
		if got := requests.Load(); got != want {
			t.Errorf("ttl %s: %d requests, want %d", ttl, got, want)
		}
	}
}

func TestHomebrewHubResolvesThePlatformOfAnID(t *testing.T) {
	source := NewHomebrewHub(nil)
	for id, want := range map[string]string{
		"homebrewhub:gba/skyland": "gba",
		"homebrewhub:snes/game":   "",
		"dlarchive:gba/skyland":   "",
	} {
		platform, found, err := source.ResolvePlatform(context.Background(), id)
		if err != nil || platform != want || found != (want != "") {
			t.Errorf("ResolvePlatform(%q) = %q, %t, %v; want %q", id, platform, found, err, want)
		}
	}
}

func TestHomebrewHubContractAcceptsNullLicenses(t *testing.T) {
	schema := providerResponseSchema(t, loadProviderContract(t, homebrewHubContract), "/api/search")
	entry := homebrewHubEntry("alpha", "Alpha", `{"filename": "alpha.gb", "playable": true}`)
	var page any
	if err := json.Unmarshal([]byte(`{"results": 1, "page_total": 1, "entries": [`+entry+`]}`), &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if err := schema.VisitJSON(page); err != nil {
		t.Fatalf("page rejected: %v", err)
	}
}
