package romsource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"app.ddd/internal/domain/rom"
)

type archiveSearchServer struct {
	*httptest.Server
	mu    sync.Mutex
	query url.Values
}

func newArchiveSearchServer(t *testing.T, docs []map[string]any, items map[string]map[string]any) *archiveSearchServer {
	t.Helper()
	s := &archiveSearchServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/advancedsearch.php" {
			s.mu.Lock()
			s.query = r.URL.Query()
			s.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"numFound": len(docs), "docs": docs}})
			return
		}
		id, ok := strings.CutPrefix(r.URL.Path, "/metadata/")
		if !ok || items[id] == nil {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(items[id])
	}))
	t.Cleanup(s.Close)
	return s
}

func jackieChanItem() map[string]any {
	return map[string]any{
		"metadata": map[string]any{"emulator": "psx", "title": "Jackie Chan Stuntmaster (USA)", "access-restricted-item": "true"},
		"files": []map[string]any{
			{"name": "playstationdisc.chd", "size": "413466521", "format": "CHD", "md5": "abc"},
			{"name": "history/files/playstationdisc.chd.~1~", "size": "10"},
			{"name": "playstationdisc_meta.xml", "size": "10"},
		},
	}
}

func newSearchSource(server *archiveSearchServer) *ArchiveOrgSearch {
	source := NewArchiveOrgSearch(server.Client())
	source.BaseURL = server.URL
	return source
}

func TestArchiveOrgSearchFindsSingleGameItemsByEmulator(t *testing.T) {
	server := newArchiveSearchServer(t,
		[]map[string]any{
			{"identifier": "psx_jchan", "title": "Jackie Chan Stuntmaster (USA)", "emulator": "psx"},
			{"identifier": "dos_item", "title": "Jackie Chan DOS", "emulator": "dosbox"},
			{"identifier": "psx_arr", "title": []string{"Jackie Chan Other"}, "emulator": []string{"psx"}},
		},
		map[string]map[string]any{
			"psx_jchan": jackieChanItem(),
			"psx_arr": {
				"metadata": map[string]any{"emulator": "psx"},
				"files":    []map[string]any{{"name": "game.chd", "size": 5}},
			},
		})

	games, err := newSearchSource(server).Search(context.Background(), rom.Query{Platform: "psx", Text: "jackie chan stuntmaster"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	q := server.query
	if !strings.Contains(q.Get("q"), "emulator:(psx)") || !strings.Contains(q.Get("q"), "title:(jackie AND chan AND stuntmaster*)") {
		t.Errorf("q = %q", q.Get("q"))
	}
	if got := q["fl[]"]; len(got) != 4 {
		t.Errorf("fl[] = %v, want 4 fields", got)
	}
	if q.Get("rows") != "50" || q.Get("output") != "json" {
		t.Errorf("rows = %q, output = %q", q.Get("rows"), q.Get("output"))
	}
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1: %+v", len(games), games)
	}
	game := games[0]
	if game.ID != "archive.org:psx_jchan/playstationdisc.chd" || game.Title != "Jackie Chan Stuntmaster (USA)" ||
		game.Region != "usa" || game.Source != "archive.org-search" || game.Platform != "psx" {
		t.Errorf("game = %+v", game)
	}
	if want := server.URL + "/download/psx_jchan/playstationdisc.chd"; game.Files[0].URL != want {
		t.Errorf("url = %q, want %q", game.Files[0].URL, want)
	}
}

func TestArchiveOrgSearchAcceptsAnArrayEmulatorAndSkipsOtherEmulators(t *testing.T) {
	server := newArchiveSearchServer(t,
		[]map[string]any{
			{"identifier": "dos_item", "title": "Jackie Chan DOS", "emulator": "dosbox"},
			{"identifier": "psx_arr", "title": []string{"Jackie Chan Other"}, "emulator": []string{"psx"}},
		},
		map[string]map[string]any{
			"psx_arr": {
				"metadata": map[string]any{"emulator": "psx"},
				"files":    []map[string]any{{"name": "game.chd", "size": 5}},
			},
		})

	games, err := newSearchSource(server).Search(context.Background(), rom.Query{Text: "jackie chan"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(games) != 1 || games[0].ID != "archive.org:psx_arr/game.chd" || games[0].Title != "Jackie Chan Other" {
		t.Fatalf("games = %+v", games)
	}
}

func TestArchiveOrgSearchFailsWhenEveryItemFails(t *testing.T) {
	server := newArchiveSearchServer(t,
		[]map[string]any{{"identifier": "gone", "title": "Jackie Chan Gone", "emulator": "psx"}},
		nil)

	if _, err := newSearchSource(server).Search(context.Background(), rom.Query{Text: "jackie"}); err == nil {
		t.Fatal("Search() error = nil, want the item failure")
	}
}

func TestArchiveOrgSearchWithoutWordsAsksNothing(t *testing.T) {
	server := newArchiveSearchServer(t, nil, nil)

	games, err := newSearchSource(server).Search(context.Background(), rom.Query{Text: " ' "})

	if err != nil || games != nil || server.query != nil {
		t.Fatalf("Search() = %v, %v; query %v", games, err, server.query)
	}
}

func TestArchiveOrgFetchGameRebuildsTheGameFromItsID(t *testing.T) {
	server := newArchiveSearchServer(t, nil, map[string]map[string]any{"psx_jchan": jackieChanItem()})
	source := newSearchSource(server)

	game, ok, err := source.FetchGame(context.Background(), "archive.org:psx_jchan/playstationdisc.chd")

	if err != nil || !ok {
		t.Fatalf("FetchGame() = %v, %v", ok, err)
	}
	if game.Title != "Jackie Chan Stuntmaster (USA)" || game.Platform != "psx" {
		t.Errorf("game = %+v", game)
	}
	if _, ok, _ := source.FetchGame(context.Background(), "lolroms:/x"); ok {
		t.Error("a foreign ID was fetched")
	}
}
