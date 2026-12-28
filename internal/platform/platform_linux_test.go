package platform

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Valar-D0haeris/alveole/internal/icon"
)

func TestCommandLines(t *testing.T) {
	exe, dir := "/usr/lib/claude-desktop/claude-desktop", "/home/é x/.local/share/alveole/profiles/a/desktop"
	for args, want := range map[string]bool{
		exe + " --user-data-dir=" + dir: true, exe + " --user-data-dir=" + dir + " -- claude://x": true, exe + " --user-data-dir=" + dir + "2": false, exe: false,
	} {
		if IsProfile(args, dir) != want {
			t.Errorf("%s: want %v", args, want)
		}
	}
	for args, want := range map[string]bool{
		exe: true, "claude-desktop": true, exe + " claude://claude.ai/new": true, exe + " --user-data-dir=" + dir: false, exe + " --type=zygote --no-sandbox": false,
		"/bin/bash " + exe: false, "/home/x/.config/Claude/claude-code/2.1/claude --resume 1": false, "/usr/lib/claude-desktop/chrome_crashpad_handler --monitor-self": false,
	} {
		if IsUsual(args) != want {
			t.Errorf("%s: want %v", args, want)
		}
	}
}

func TestShortcut(t *testing.T) {
	dir := t.TempDir()
	ico, err := icon.Profile("Été", "#4F6BED")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.ico"), ico, 0o600); err != nil {
		t.Fatal(err)
	}
	// Names and folders may hold anything: the program must get them unchanged.
	exe := filepath.Join(dir, "a $HOME `b` \\ é.sh")
	out := filepath.Join(dir, "out")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s|' \"$@\" > '"+out+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := Shortcut{Path: filepath.Join(dir, "Claude – Été.desktop"), Target: exe, Args: `--root "/x/$a %f \ é" launch ete`, Icon: filepath.Join(dir, "icon.ico"), Description: "Été"}
	if err := CreateShortcut(s); err != nil {
		t.Fatal(err)
	}
	if args, err := ShortcutArgs(s.Path); err != nil || args != s.Args {
		t.Fatalf("%q %v", args, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "icon.png"))
	if img, err := png.Decode(bytes.NewReader(b)); err != nil || img.Bounds().Dx() != 256 {
		t.Fatal("bad picture: ", err)
	}
	if _, err := exec.LookPath("gio"); err != nil {
		t.Skip("gio is needed to open the shortcut")
	}
	if b, err := exec.Command("gio", "launch", s.Path).CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	if got := wait(out); got != `--root|/x/$a %f \ é|launch|ete|` {
		t.Fatalf("%q", got)
	}
}

func wait(path string) string {
	var b []byte
	for end := time.Now().Add(10 * time.Second); len(b) == 0 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, _ = os.ReadFile(path)
	}
	return string(b)
}

func TestShortcutNames(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/d")
	if l, err := ShortcutPaths("a/b\nc", false, true); err != nil || !slices.Equal(l, []string{"/d/applications/a_bc.desktop"}) {
		t.Fatal(l, err)
	}
	if b := desktopFile(Shortcut{}, "x\nExec=evil"); strings.Contains(string(b), "\nExec") {
		t.Fatal("a name added a line")
	}
}

func TestCloseIncludesTheStubborn(t *testing.T) {
	for _, script := range []string{"sleep 30; true", "trap '' TERM; while :; do sleep 1; done"} {
		c := exec.Command("sh", "-c", script)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- c.Wait() }()
		time.Sleep(200 * time.Millisecond)
		list, err := Processes()
		if err != nil || !slices.ContainsFunc(list, func(p Process) bool {
			return p.PID == c.Process.Pid && p.Name == "sh" && strings.HasSuffix(p.Args, script)
		}) {
			t.Fatal("not found", err)
		}
		if err := Close([]int{c.Process.Pid}); err != nil {
			t.Fatal(err)
		}
		<-done
	}
}

// The terminal is replaced by a script that runs what it is given, without our environment.
func TestTerminalCarriesTheProfile(t *testing.T) {
	bin, base, work := t.TempDir(), filepath.Join(t.TempDir(), "é 'x"), t.TempDir()
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(bin, "out")
	for name, text := range map[string]string{
		"xdg-terminal-exec": "exec env -i HOME=" + bin + " PATH=" + bin + ":/usr/bin:/bin SHELL=/bin/true ANTHROPIC_API_KEY=other CLAUDE_X=other \"$@\"",
		"claude":            "echo \"$CLAUDE_CONFIG_DIR|$BROWSER|$ANTHROPIC_API_KEY|$CLAUDE_X|$PWD\" > " + out,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+text+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	if err := Terminal("a", "É 'x' $(false)", base, append(os.Environ(), "CLAUDE_CONFIG_DIR="+base+"/code", "BROWSER="+base+"/browser.sh"), work); err != nil {
		t.Fatal(err)
	}
	if got, want := wait(out), base+"/code|"+base+"/browser.sh|||"+work+"\n"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

func TestRelay(t *testing.T) {
	dir := t.TempDir()
	path, err := BrowserRelay(dir, "/bin/echo", []string{"--user-data-dir=/x/é 'y/web"})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := exec.Command(path, "https://x/?a=1&b=$c").Output(); err != nil || string(b) != "--user-data-dir=/x/é 'y/web https://x/?a=1&b=$c\n" {
		t.Fatalf("%s %v", b, err)
	}
}
