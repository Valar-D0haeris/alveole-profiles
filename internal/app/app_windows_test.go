package app

import (
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/Valar-D0haeris/alveole/internal/platform"
)

// use runs a program that names a folder.
func use(t *testing.T, dir string) func() {
	c := exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 >nul & rem "+dir)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	return func() {
		_ = exec.Command("taskkill", "/t", "/f", "/pid", strconv.Itoa(c.Process.Pid)).Run()
		_ = c.Wait()
	}
}

func linkFolder(t *testing.T, from, to string) {
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", to, from).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
}

func TestOldShortcutIsReplacedAndOthersKept(t *testing.T) {
	a := newApp(t)
	p := save(t, a, Change{Name: "Old", Desktop: true})
	for args, removed := range map[string]bool{
		`-File "C:\ClaudeProfiles\app\Launch-Claude.ps1" -Profile old`: true, "-Profile old": false, "launch other": false,
	} {
		p = save(t, a, Change{ID: p.ID, Name: "Old", Desktop: true})
		mine := p.Shortcuts[0]
		if err := platform.CreateShortcut(platform.Shortcut{Path: mine, Target: a.Exe, Args: args}); err != nil {
			t.Fatal(err)
		}
		p = save(t, a, Change{ID: p.ID, Name: "Old", Desktop: true})
		if (p.Shortcuts[0] == mine) != removed {
			t.Errorf("%s: %v", args, p.Shortcuts)
		}
		_ = os.Remove(mine)
	}
}
