package romsource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
)

func retroBrewsSource(t *testing.T, slug string, status int, body string) *RetroBrews {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/retrobrews/some-games/abc123/gamelist.xml" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return NewRetroBrews(server.Client(), WithRetroBrewsBaseURL(server.URL), WithRetroBrewsRepositories(map[string]RetroBrewsRepository{
		slug: {Name: "some-games", Commit: "abc123", Missing: []string{"gone.gba"}},
	}))
}

func TestRetroBrewsListsTheGameList(t *testing.T) {
	logs := captureLogs(t)
	source := retroBrewsSource(t, "gba", http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?>
<gameList>
  <game><path>./zeta one.bin</path><name>Zeta &amp; One</name><desc>text</desc></game>
  <game><path>/alpha.gba</path><name>Alpha</name></game>
  <game><path>./gone.gba</path><name>Gone</name></game>
  <game><path>./manual.txt</path><name>Manual</name></game>
  <game><path>./../escape.gba</path><name>Escape</name></game>
</gameList>`)

	games, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gba")))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(games) != 2 || games[0].Title() != "Alpha" || games[1].Title() != "Zeta & One" {
		t.Fatalf("games = %+v, want Alpha and Zeta & One", games)
	}
	if got := games[0].Files()[0].URL(); got != source.BaseURL+"/retrobrews/some-games/abc123/alpha.gba" {
		t.Errorf("alpha url = %q", got)
	}
	zeta := games[1]
	if zeta.ID() != "retrobrews:gba/zeta one.bin" || zeta.Source() != "retrobrews" || zeta.Platform() != "gba" {
		t.Errorf("zeta = %+v", zeta)
	}
	file := zeta.Files()[0]
	if file.Name() != "zeta one.gba" || file.URL() != source.BaseURL+"/retrobrews/some-games/abc123/zeta%20one.bin" {
		t.Errorf("zeta file = %+v, want the .bin ROM installed as .gba", file)
	}
	if logLines(logs.String(), "platform=gba", "games=2", "without_rom=3") != 1 {
		t.Errorf("logs = %s", logs.String())
	}
}

func TestRetroBrewsReportsAnUnusableGameList(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"status":    {http.StatusNotFound, "404: Not Found", "404"},
		"not XML":   {http.StatusOK, "plain", "decode game list"},
		"other XML": {http.StatusOK, "<html></html>", "decode game list"},
		"truncated": {http.StatusOK, "<gameList><game><path>./a.gba</path>", "decode game list"},
		"too large": {http.StatusOK, "<gameList>" + strings.Repeat(" ", retroBrewsMaxResponseBytes) + "</gameList>", errBodyTooLarge.Error()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			source := retroBrewsSource(t, "gba", tc.status, tc.body)
			games, err := source.Search(context.Background(), catalog.NewQuery(catalog.WithQueryPlatform("gba")))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("games = %+v, err = %v, want an error with %q", games, err, tc.want)
			}
		})
	}
}

func TestRetroBrewsResolvesThePlatformOfAnID(t *testing.T) {
	source := NewRetroBrews(nil)
	for id, want := range map[string]string{
		"retrobrews:genesis/oldtowers.bin": "genesis",
		"retrobrews:psx/game.bin":          "",
		"homebrewhub:nes/game":             "",
	} {
		platform, found, err := source.ResolvePlatform(context.Background(), id)
		if err != nil || platform != want || found != (want != "") {
			t.Errorf("ResolvePlatform(%q) = %q, %t, %v; want %q", id, platform, found, err, want)
		}
	}
}

func TestRetroBrewsContractIsValidOpenAPI(t *testing.T) {
	loadProviderContract(t, "../../../contract/openapi/retrobrews.yaml")
}
