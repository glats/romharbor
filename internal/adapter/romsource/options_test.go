package romsource

import (
	"testing"
	"time"
)

func TestSourceFunctionalOptions(t *testing.T) {
	sets := map[string][]string{"nes": {"custom-item"}}
	archive := NewArchiveOrg(nil, WithArchiveOrgBaseURL("https://archive.example"), WithArchiveOrgSets(sets))
	if archive.BaseURL != "https://archive.example" || len(archive.Sets["nes"]) != 1 || archive.Sets["nes"][0] != "custom-item" {
		t.Fatalf("unexpected ArchiveOrg config: %+v", archive)
	}

	dl := NewDlArchive(nil, WithDlArchiveBaseURL("https://dl.example"), WithDlArchiveTTL(time.Minute))
	if dl.BaseURL != "https://dl.example" || dl.TTL != time.Minute {
		t.Fatalf("unexpected DlArchive config: %+v", dl)
	}

	lol := NewLolRoms(nil, WithLolRomsBaseURL("https://lol.example"))
	if lol.BaseURL != "https://lol.example" {
		t.Fatalf("unexpected LolRoms config: %+v", lol)
	}
}
