package romlibrary

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"app.ddd/internal/domain/rom/catalog"
	"app.ddd/internal/domain/rom/install"
)

func TestVerifierArchiveContracts(t *testing.T) {
	for _, tc := range []struct {
		name, ext string
		platform  catalog.Platform
		want      string
	}{{"single", "zip", snesPlatform, "rom"}, {"arcade", "zip", catalog.NewPlatform(catalog.WithPlatformDir("arcade"), catalog.WithPlatformExtensions([]string{".zip"})), "archive"}} {
		t.Run(tc.name, func(t *testing.T) {
			a := zipArchive(t, []zipEntry{{name: "Game.sfc", body: "rom"}})
			s := serve(t, servedBody(a))
			l, _ := newLibrary(t)
			r, e := l.Install(context.Background(), install.NewInstallRequest(catalog.NewGame(), catalog.NewFile(catalog.WithFileName("Game."+tc.ext), catalog.WithFileURL(s.URL)), tc.platform), nil)
			if e != nil {
				t.Fatal(e)
			}
			got, _ := os.ReadFile(l.abs(r.Path()))
			if tc.want == "rom" && string(got) != "rom" || tc.want == "archive" && string(got) != string(a) {
				t.Fatal("wrong bytes")
			}
		})
	}
}

func TestVerifierChecksumCancel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "part")
	_ = os.WriteFile(p, []byte("abc"), 0o600)
	ctx, c := context.WithCancel(context.Background())
	c()
	if e := newChecksums(catalog.NewFile(catalog.WithFileMD5("bad"))).hashFile(ctx, p); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
