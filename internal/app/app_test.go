//go:build windows || linux

package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Valar-D0haeris/alveole/internal/platform"
	"github.com/Valar-D0haeris/alveole/internal/profile"
)

var ext = map[string]string{"windows": ".lnk", "linux": ".desktop"}[runtime.GOOS]

func newApp(t *testing.T) *App {
	desk := t.TempDir()
	shortcutPaths = func(name string, desktop, menu bool) ([]string, error) {
		if !desktop {
			return nil, nil
		}
		return []string{filepath.Join(desk, name+ext)}, nil
	}
	t.Cleanup(func() { shortcutPaths = platform.ShortcutPaths })
	return New(filepath.Join(t.TempDir(), "data é"), filepath.Join(t.TempDir(), "alveole"))
}

func save(t *testing.T, a *App, c Change) profile.Profile {
	t.Helper()
	if c.Color == "" {
		c.Color = "#4F6BED"
	}
	p, err := a.Save(c)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProfileLife(t *testing.T) {
	a := newApp(t)
	p := save(t, a, Change{Name: " Été & Cie ", Desktop: true, Projects: []string{"k"}})
	if p.ID != "ete-cie" || !p.Shared || len(p.Shortcuts) != 1 {
		t.Fatalf("%+v", p)
	}
	args, err := platform.ShortcutArgs(p.Shortcuts[0])
	if err != nil || args != `--root "`+string(a.Dir)+`" launch ete-cie` {
		t.Fatal(args, err)
	}
	twin := save(t, a, Change{Name: "Été & Cie", Desktop: true})
	if twin.ID == p.ID || twin.Shortcuts[0] == p.Shortcuts[0] || twin.Shared {
		t.Fatalf("twin mixed up: %+v", twin)
	}
	old := p.Shortcuts[0]
	p = save(t, a, Change{ID: p.ID, Name: "New", Desktop: true}) // projects not sent: kept
	if _, err := os.Stat(old); err == nil || len(p.Projects) != 1 {
		t.Fatal("rename left something behind", p.Projects)
	}
	p = save(t, a, Change{ID: p.ID, Name: "New", Projects: []string{}})
	if len(p.Projects) != 0 || !p.Shared || len(p.Shortcuts) != 0 {
		t.Fatalf("shared conversations must stay visible: %+v", p)
	}
	if err := a.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.sub(p.ID, "")); err == nil {
		t.Fatal("data left")
	}
	if l, _ := a.Dir.List(); len(l) != 1 || l[0].ID != twin.ID {
		t.Fatal(l)
	}
}

func TestOnlyOurMenuFolderIsRemoved(t *testing.T) {
	a := newApp(t)
	for name, kept := range map[string]bool{"Desktop": true, menuFolder: false} {
		dir := filepath.Join(t.TempDir(), name)
		shortcutPaths = func(string, bool, bool) ([]string, error) { return []string{filepath.Join(dir, "x"+ext)}, nil }
		p := save(t, a, Change{Name: "a"})
		a.removeShortcuts(&p)
		if _, err := os.Stat(dir); (err == nil) != kept {
			t.Errorf("%s: kept %v", name, err == nil)
		}
	}
}

func TestSaveRefuses(t *testing.T) {
	a := newApp(t)
	for want, c := range map[string]Change{
		"err.name": {Name: " ", Color: "#000000"}, "err.color": {Name: "a", Color: "red"}, "err.folder": {Name: "a", Color: "#000000", WorkDir: filepath.Join("nope", "nope")},
		"err.picture": {Name: "a", Color: "#000000", IconType: "picture", Picture: []byte("x")}, "err.profile": {ID: "gone", Name: "a", Color: "#000000"},
	} {
		if _, err := a.Save(c); err == nil || Explain(err).Key != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	if l, _ := a.Dir.List(); len(l) != 0 {
		t.Fatal("something was saved")
	}
}

func TestDeleteRefusesAProfileInUse(t *testing.T) {
	a := newApp(t)
	p := save(t, a, Change{Name: "Busy"})
	stop := use(t, a.sub(p.ID, "desktop"))
	defer stop()
	var e Error
	if err := a.Delete(p.ID); !errors.As(err, &e) || e.Key != "err.inUse" || e.Arg == "" {
		t.Fatal(err)
	}
	if _, err := a.Dir.Get(p.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteDoesNotFollowJunctions(t *testing.T) {
	a := newApp(t)
	p := save(t, a, Change{Name: "J"})
	outside := t.TempDir()
	kept := filepath.Join(outside, "kept.txt")
	if err := os.WriteFile(kept, nil, 0o400); err != nil {
		t.Fatal(err)
	}
	linkFolder(t, outside, a.sub(p.ID, "junction"))
	if err := a.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("a file outside the profile was erased")
	}
	_ = os.Chmod(kept, 0o600)
}

func TestLinks(t *testing.T) {
	for link, ok := range map[string]bool{
		"claude://login?code=a-b_c%20&x=(1)": true, "claude://": false, "https://claude.ai": false, `claude://x" --inspect`: false, "claude://x y": false, "claude://x\n": false, "claude://" + strings.Repeat("a", 8000): false,
	} {
		if (CheckLink(link) == nil) != ok {
			t.Errorf("%.40q: want %v", link, ok)
		}
	}
}
