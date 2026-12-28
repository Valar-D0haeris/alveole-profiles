package profile

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestNewID(t *testing.T) {
	d := Dir(t.TempDir())
	for name, want := range map[string]string{"Client Été & Cie": "client-ete-cie", "  ": "profile", "日本": "profile", "A--b": "a-b"} {
		if got := d.NewID(name, nil); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
	os.MkdirAll(filepath.Join(string(d), "profiles", "work"), 0o700)
	if got := d.NewID("Work", nil); got != "work-2" {
		t.Errorf("the data of a deleted profile must not be reused: %q", got)
	}
}

func TestPathRefusesEscapes(t *testing.T) {
	for _, id := range []string{"", "..", "a/b", `a\b`, "A", "a-", "-a", "a..b"} {
		if _, err := Dir("x").Path(id); err == nil {
			t.Errorf("%q accepted", id)
		}
	}
}

func TestDamagedFileFallsBackToBackup(t *testing.T) {
	d := Dir(t.TempDir())
	add := func(id string) {
		if err := d.Update(func(l []Profile) ([]Profile, error) { return append(l, Profile{ID: id}), nil }); err != nil {
			t.Fatal(err)
		}
	}
	add("a")
	add("b")
	os.WriteFile(d.file(), []byte(`{"profiles":[`), 0o600)
	if l, err := d.List(); err != nil || len(l) != 1 || l[0].ID != "a" {
		t.Fatalf("got %v, %v", l, err)
	}
}

func TestReadsFormerApplicationFile(t *testing.T) {
	d := Dir(t.TempDir())
	os.WriteFile(d.file(), []byte("\xEF\xBB\xBF"+`{"version":1,"profiles":[{"id":"x","name":"É","color":"#111111","iconType":"claude","shortcuts":[],"desktopShortcut":false}]}`), 0o600)
	p, err := d.Get("x")
	if err != nil || p.Name != "É" || p.Desktop || !p.StartMenu {
		t.Fatalf("got %+v, %v", p, err)
	}
	if _, err := d.Get("y"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	d := Dir(t.TempDir())
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if err := d.Update(func(l []Profile) ([]Profile, error) { return append(l, Profile{ID: d.NewID("p", l)}), nil }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if l, _ := d.List(); len(l) != 12 {
		t.Fatalf("%d profiles", len(l))
	}
}
