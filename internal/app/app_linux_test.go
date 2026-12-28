package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Valar-D0haeris/alveole/internal/platform"
)

// use runs a program that names a folder.
func use(t *testing.T, dir string) func() {
	c := exec.Command("sh", "-c", "sleep 30; true", "sh", dir)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	return func() { _ = platform.Close([]int{c.Process.Pid}); _ = c.Process.Kill(); _ = c.Wait() }
}

func linkFolder(t *testing.T, from, to string) {
	if err := os.Symlink(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestInstallThenUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	exe := filepath.Join(t.TempDir(), "alveole")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := New(platform.DataDir(), exe)
	for range 2 { // again, as an update
		if err := a.Install(); err != nil {
			t.Fatal(err)
		}
		a.Exe = exe
	}
	installed := filepath.Join(home, ".local/share/alveole/app/alveole")
	if err := exec.Command(installed).Run(); err != nil {
		t.Fatal("the installed program does not start: ", err)
	}
	if platform.LinksActive() {
		t.Fatal("links were taken without asking")
	}
	if err := platform.OpenLinkSettings(); err != nil || !platform.LinksActive() {
		t.Fatal("links not connected: ", err)
	}
	if err := a.Install(); err != nil || !platform.LinksActive() {
		t.Fatal("an update lost the links: ", err)
	}
	apps := filepath.Join(home, ".local/share/applications")
	files, _ := filepath.Glob(filepath.Join(apps, "*.desktop"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	if _, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command("desktop-file-validate", files...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	if err := a.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if files, _ = filepath.Glob(filepath.Join(apps, "*.desktop")); len(files) != 0 || platform.LinksActive() {
		t.Fatal("left behind: ", files)
	}
}
