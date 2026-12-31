package install

import (
	"errors"
	"strings"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
)

func TestPlanInstallAppliesTheExtensionPolicy(t *testing.T) {
	snes := catalog.NewPlatform(catalog.WithPlatformSlug("snes"), catalog.WithPlatformExtensions([]string{".sfc", ".smc"}))
	arcade := catalog.NewPlatform(catalog.WithPlatformSlug("arcade"), catalog.WithPlatformExtensions([]string{".zip", ".7z"}))
	tests := []struct {
		name     string
		platform catalog.Platform
		file     catalog.File
		want     InstallPlan
		wantErr  string
	}{
		{
			name:     "a plain ROM keeps its extension",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Chrono Trigger (USA).sfc"), catalog.WithFileSize(16)),
			want:     InstallPlan{folder: "snes", base: "Chrono Trigger (USA)", ext: ".sfc", size: 16},
		},
		{
			name:     "the case of the extension is kept",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Game.SFC")),
			want:     InstallPlan{folder: "snes", base: "Game", ext: ".SFC"},
		},
		{
			name:     "an archive the platform does not accept is opened",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Bundle.zip"), catalog.WithFileArchive(true)),
			want:     InstallPlan{folder: "snes", base: "Bundle", ext: ".zip", archive: true},
		},
		{
			name:     "an archive the platform lists is the ROM itself",
			platform: arcade,
			file:     catalog.NewFile(catalog.WithFileName("pacman.zip"), catalog.WithFileArchive(true)),
			want:     InstallPlan{folder: "arcade", base: "pacman", ext: ".zip"},
		},
		{
			name:     "a file without an extension is refused",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Game")),
			wantErr:  "has no extension to install under",
		},
		{
			name:     "an extension the platform does not accept is refused",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Game.md")),
			wantErr:  "is not a ROM for the snes library",
		},
		{
			name:     "a file that must be opened but is not an archive is refused",
			platform: snes,
			file:     catalog.NewFile(catalog.WithFileName("Game.sfc"), catalog.WithFileArchive(true)),
			wantErr:  "unsupported archive format for Game.sfc",
		},
		{
			name:     "a folder that leaves the library is refused",
			platform: catalog.NewPlatform(catalog.WithPlatformSlug("snes"), catalog.WithPlatformDir("../escape"), catalog.WithPlatformExtensions([]string{".sfc"})),
			file:     catalog.NewFile(catalog.WithFileName("Game.sfc")),
			wantErr:  "is not a folder of the library",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := PlanInstall(tt.platform, tt.file)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("PlanInstall() error = nil, want one containing %q", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("PlanInstall() error = %v, want one containing %q", err, tt.wantErr)
				}
				if !errors.Is(err, ErrNotRetryable) {
					t.Errorf("PlanInstall() error = %v, want a failure a retry cannot fix", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("PlanInstall() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("PlanInstall() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSkipInstallFollowsTheDomainPolicy(t *testing.T) {
	plan := InstallPlan{folder: "snes", base: "Game", ext: ".sfc", size: 16}
	tests := []struct {
		name     string
		plan     InstallPlan
		existing ExistingFile
		want     bool
	}{
		{
			name:     "the library holds the same file",
			plan:     plan,
			existing: ExistingFile{exists: true, regular: true, size: 16},
			want:     true,
		},
		{
			name:     "the library holds a file of another size",
			plan:     plan,
			existing: ExistingFile{exists: true, regular: true, size: 32},
		},
		{
			name: "the library holds nothing",
			plan: plan,
		},
		{
			name:     "the library holds a folder",
			plan:     plan,
			existing: ExistingFile{exists: true, size: 16},
		},
		{
			name:     "the published size is unknown",
			plan:     InstallPlan{folder: "snes", base: "Game", ext: ".sfc"},
			existing: ExistingFile{exists: true, regular: true},
		},
		{
			name:     "an archive is downloaded again",
			plan:     InstallPlan{folder: "snes", base: "Bundle", ext: ".zip", archive: true, size: 16},
			existing: ExistingFile{exists: true, regular: true, size: 16},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SkipInstall(tt.plan, tt.existing); got != tt.want {
				t.Errorf("SkipInstall() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSkipSetFollowsTheDomainPolicy(t *testing.T) {
	if !SkipSet(ExistingFile{exists: true, regular: true}) {
		t.Error("SkipSet() = false, want the set present")
	}
	if SkipSet(ExistingFile{exists: true}) {
		t.Error("SkipSet() = true, want a folder without an index to be no set")
	}
	if SkipSet(ExistingFile{}) {
		t.Error("SkipSet() = true, want an empty library to hold no set")
	}
}

func TestLibraryPathKeepsTheTargetInsideTheLibrary(t *testing.T) {
	tests := []struct {
		name    string
		folder  string
		file    string
		want    string
		wantErr bool
	}{
		{name: "a file of a platform folder", folder: "snes", file: "Game.sfc", want: "snes/Game.sfc"},
		{name: "a folder of a set", folder: "psx", file: "Game", want: "psx/Game"},
		{name: "the library root is not a folder", folder: ".", file: "Game.sfc", wantErr: true},
		{name: "a parent folder is not a folder", folder: "..", file: "Game.sfc", wantErr: true},
		{name: "a nested path is not a folder", folder: "a/b", file: "Game.sfc", wantErr: true},
		{name: "an absolute path is not a folder", folder: "/etc", file: "Game.sfc", wantErr: true},
		{name: "a name with a separator is refused", folder: "snes", file: "a/Game.sfc", wantErr: true},
		{name: "a name that is a parent reference is refused", folder: "snes", file: "..", wantErr: true},
		{name: "an empty name is refused", folder: "snes", file: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LibraryPath(tt.folder, tt.file)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("LibraryPath(%q, %q) error = nil, want the path refused", tt.folder, tt.file)
				}
				if !errors.Is(err, catalog.ErrOutsideLibrary) {
					t.Errorf("LibraryPath(%q, %q) error = %v, want ErrOutsideLibrary", tt.folder, tt.file, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("LibraryPath(%q, %q) error = %v", tt.folder, tt.file, err)
			}
			if got != tt.want {
				t.Errorf("LibraryPath(%q, %q) = %q, want %q", tt.folder, tt.file, got, tt.want)
			}
		})
	}
}
