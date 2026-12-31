package romlibrary

import (
	"context"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

// L-07: a file installs only under an extension the platform accepts.
func TestInstallRefusesAFileThePlatformDoesNotAccept(t *testing.T) {
	body := []byte("genesis-rom")
	srv := serve(t, servedBody(body))
	l, root := newLibrary(t)

	_, err := l.Install(context.Background(), install.NewInstallRequest(
		catalog.NewGame(),
		catalog.NewFile(catalog.WithFileName("Game.md"), catalog.WithFileSize(int64(len(body))), catalog.WithFileURL(srv.URL)),
		snesPlatform,
	), nil)

	if err == nil {
		t.Fatal("Install() error = nil, want the file refused")
	}
	if files := installedFiles(t, root); len(files) != 0 {
		t.Errorf("library files = %v, want none", files)
	}
}

// L-18: the library root is not a folder of the library.
func TestInstallRefusesTheLibraryRootAsTheFolder(t *testing.T) {
	body := []byte("rom")
	srv := serve(t, servedBody(body))
	l, root := newLibrary(t)
	inRoot := catalog.NewPlatform(catalog.WithPlatformSlug("snes"), catalog.WithPlatformDir("."), catalog.WithPlatformExtensions([]string{".sfc"}))

	_, err := l.Install(context.Background(), install.NewInstallRequest(
		catalog.NewGame(),
		catalog.NewFile(catalog.WithFileName("Game.sfc"), catalog.WithFileSize(int64(len(body))), catalog.WithFileURL(srv.URL)),
		inRoot,
	), nil)

	if err == nil {
		t.Fatal("Install() error = nil, want the library root refused as a folder")
	}
	if files := installedFiles(t, root); len(files) != 0 {
		t.Errorf("library files = %v, want none", files)
	}
}
