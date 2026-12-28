package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCommandLines(t *testing.T) {
	dir := `C:\Alv\profiles\a\desktop`
	for args, want := range map[string]bool{
		`"C:\x\claude.exe" --user-data-dir="` + dir + `"`:      true,
		`"C:\x\claude.exe" --user-data-dir=` + dir + ` -- "x"`: true,
		`"C:\x\claude.exe" "--user-data-dir=` + dir + `"`:      true,
		`"C:\x\claude.exe" --user-data-dir="` + dir + `2"`:     false,
		`"C:\x\claude.exe" --user-data-dir=C:\Alv\profiles\a`:  false,
		`"C:\x\claude.exe"`: false,
	} {
		if IsProfile(args, dir) != want {
			t.Errorf("%s: want %v", args, want)
		}
	}
	base := `"C:\Users\x\AppData\Local\AnthropicClaude\app-19.1.2\claude.exe"`
	for args, want := range map[string]bool{
		base + " --startup": true, base: true,
		`"C:\Program Files\WindowsApps\AnthropicPBC.Claude_19.1_x64__abc\app\Claude.exe"`: true,
		base + " --user-data-dir=" + dir: false, base + " --type=gpu-process": false,
		`"C:\Users\x\AppData\Roaming\Claude\claude-code\2.1\a\claude.exe" --resume=1`: false,
	} {
		if IsUsual(args) != want {
			t.Errorf("%s: want %v", args, want)
		}
	}
}

func TestVersions(t *testing.T) {
	if !newer("19.10", "19.9.5") || newer("1.2", "1.2.0") || newer("4.9", "19.1") {
		t.Fatal("wrong order")
	}
	for name, want := range map[string]bool{
		"AnthropicPBC.Claude_19.39161.4.0_x64__fnn82j28hfe8t": true, "Claude_4.23118.0.0_x64__pzs8sxrjxfjjc": true, "Claude_9.0_x64__evil000000000": false,
	} {
		if storePackage.MatchString(name) != want {
			t.Error(name)
		}
	}
}

func TestCleanEnv(t *testing.T) {
	for _, v := range []string{"CLAUDE_CODE_X", "ANTHROPIC_API_KEY", "ELECTRON_RUN_AS_NODE", "Claude_Y"} {
		t.Setenv(v, "secret")
	}
	if slices.ContainsFunc(CleanEnv(), func(s string) bool { return strings.HasSuffix(s, "=secret") }) {
		t.Fatal("inherited")
	}
}

func TestShortcut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Claude – Été.lnk")
	s := Shortcut{Path: path, Target: `C:\Windows\System32\cmd.exe`, Args: "launch ete", Icon: `C:\Windows\System32\cmd.exe`, Description: "Été", AppID: "Alveole.ete"}
	if err := CreateShortcut(s); err != nil {
		t.Fatal(err)
	}
	if args, err := ShortcutArgs(path); err != nil || args != s.Args {
		t.Fatalf("%q %v", args, err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(strings.ReplaceAll(string(b), "\x00", ""), s.AppID) {
		t.Fatal("no taskbar identity")
	}
}

func TestProcessesAndClose(t *testing.T) {
	c := exec.Command("ping", "-n", "30", "127.0.0.1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	list, err := Processes()
	if err != nil || !slices.ContainsFunc(list, func(p Process) bool { return p.PID == c.Process.Pid && strings.Contains(p.Args, "-n 30") }) {
		t.Fatal("not found", err)
	}
	start := time.Now()
	if err := Close([]int{c.Process.Pid}); err != nil {
		t.Fatal(err)
	}
	_ = c.Wait()
	if time.Since(start) > 8*time.Second {
		t.Fatal("too slow")
	}
}

func TestRelayQuotesTheFolder(t *testing.T) {
	path, err := BrowserRelay(t.TempDir(), `C:\Program Files\b.exe`, []string{`--user-data-dir=C:\Été x\web`, "--no-first-run"})
	b, _ := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `start "" "C:\Program Files\b.exe" --user-data-dir="C:\Été x\web" --no-first-run %*`) {
		t.Fatalf("%s %v", b, err)
	}
}

func TestConsoleKeepsItsKeyboard(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out é.txt")
	script := "[IO.File]::WriteAllText($env:ALV_OUT, \"$([Console]::IsInputRedirected) $env:ALV_NAME $PWD\")"
	dir := t.TempDir()
	if _, err := console([]string{powershell(), "-NoProfile", "-Command", script}, append(os.Environ(), "ALV_OUT="+out, "ALV_NAME=É & x"), dir); err != nil {
		t.Fatal(err)
	}
	var b []byte
	for end := time.Now().Add(20 * time.Second); len(b) == 0 && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		b, _ = os.ReadFile(out)
	}
	if string(b) != "False É & x "+dir {
		t.Fatalf("%q", b)
	}
}
