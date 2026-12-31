package catalog

import (
	"errors"
	"reflect"
	"testing"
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

func TestValidateGameAggregate(t *testing.T) {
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
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.game.Validate(); !errors.Is(err, ErrInvalidGame) {
				t.Fatalf("err = %v, want ErrInvalidGame", err)
			}
		})
	}
}
