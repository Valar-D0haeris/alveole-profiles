package platform

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"github.com/Valar-D0haeris/alveole/internal/icon"
)

// What Claude Desktop does on Linux is recorded in docs/adr/0004.

const (
	appName     = "Alvéole"
	linkFile    = "alveole-links.desktop"
	claudeEntry = "com.anthropic.Claude.desktop"
	linkScheme  = "x-scheme-handler/claude"
	linkLine    = "MimeType=" + linkScheme + ";"
)

// Claude rewrites its command line: the arguments are then separated by spaces.
var usualClaude = regexp.MustCompile(`^\S*claude-desktop(?:\s|$)`)

// xdg returns a base folder. The specification says to ignore relative paths.
func xdg(variable, fallback string) string {
	if d := os.Getenv(variable); filepath.IsAbs(d) {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

func applications() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications")
}

func output(name string, args ...string) string {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// FindClaude returns the installed version.
func FindClaude() (Claude, bool) {
	path, err := exec.LookPath("claude-desktop")
	if err != nil {
		return Claude{}, false
	}
	version := output("dpkg-query", "-W", "-f", "${Version}", "claude-desktop")
	if version == "" {
		version = "?" // not installed by apt
	}
	return Claude{path, version}, true
}

// MainAppData is the data folder of the usual Claude.
func MainAppData() string { return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "Claude") }

// DataDir is where Alvéole keeps the profiles.
func DataDir() string { return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "alveole") }

func commandLine(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return "" // it just ended
	}
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
}

// Processes lists the programs of this user, with their command line.
func Processes() ([]Process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var list []Process
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if s, ok := info.Sys().(*syscall.Stat_t); !ok || int(s.Uid) != os.Getuid() {
			continue
		}
		if args := commandLine(pid); args != "" { // empty: ended, or part of the system
			name, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
			list = append(list, Process{pid, strings.TrimSpace(string(name)), args})
		}
	}
	return list, nil
}

// IsUsual recognises the main process of the usual Claude, not a profile.
func IsUsual(args string) bool {
	return !IsHelper(args) && !strings.Contains(args, "--user-data-dir") && usualClaude.MatchString(args)
}

// Close asks these programs to quit, then ends those that do not.
func Close(pids []int) error {
	before := map[int]string{}
	for _, p := range pids {
		if before[p] = commandLine(p); before[p] != "" {
			_ = syscall.Kill(p, syscall.SIGTERM)
		}
	}
	// The same number may be given to another program: compare the command line too.
	gone := func(limit time.Duration) (left []int) {
		for end := time.Now().Add(limit); ; time.Sleep(50 * time.Millisecond) {
			left = nil
			for p, args := range before {
				if args != "" && commandLine(p) == args {
					left = append(left, p)
				}
			}
			if len(left) == 0 || time.Now().After(end) {
				return left
			}
		}
	}
	for _, p := range gone(5 * time.Second) {
		_ = syscall.Kill(p, syscall.SIGKILL)
	}
	if left := gone(5 * time.Second); len(left) > 0 {
		return fmt.Errorf("process %d does not stop", left[0])
	}
	return nil
}

// Start runs a program on its own: it outlives us.
func Start(exe string, args, env []string, dir string) error {
	c := exec.Command(exe, args...)
	c.Env, c.Dir = env, dir
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }() // or it would stay listed after it ends
	return nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Terminal opens Claude Code in a new terminal. Some terminals are started by a service that does
// not get our environment: a small script carries it. The script stays in the command line, so we
// know the profile is in use.
func Terminal(_, name, base string, env []string, dir string) error {
	path := filepath.Join(base, "terminal.sh")
	lines := []string{"#!/bin/sh", "# Written by Alvéole each time the terminal is opened.",
		`for v in $(env | sed -n 's/^\(\(CLAUDE\|ANTHROPIC\)[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$v"; done`}
	for _, e := range env {
		if k, v, _ := strings.Cut(e, "="); k == "CLAUDE_CONFIG_DIR" || k == "BROWSER" {
			lines = append(lines, "export "+k+"="+quote(v))
		}
	}
	lines = append(lines, `export PATH="$HOME/.local/bin:$PATH"`, "cd "+quote(dir)+" || exit 1",
		`printf '\033]0;%s\007' `+quote("Claude Code - "+strings.Map(printable, name)), "claude", `"${SHELL:-/bin/sh}"`, "")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	for _, t := range [][]string{{"xdg-terminal-exec"}, {"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xterm", "-e"}} {
		if exe, err := exec.LookPath(t[0]); err == nil {
			return Start(exe, append(t[1:], "/bin/sh", path), env, dir)
		}
	}
	return errors.New("no terminal found")
}

func printable(r rune) rune {
	if r < ' ' || r == 0x7f {
		return -1
	}
	return r
}

// FindBrowser returns a browser that accepts a separate data folder. Those installed by snap
// are left out: they cannot write there.
func FindBrowser() string {
	for _, name := range []string{"google-chrome", "google-chrome-stable", "microsoft-edge", "brave-browser", "chromium"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if real, err := filepath.EvalSymlinks(path); err == nil && !strings.HasPrefix(path, "/snap/") && filepath.Base(real) != "snap" {
			return path
		}
	}
	return ""
}

// BrowserRelay writes the small script Claude Code calls to open its sign-in page.
func BrowserRelay(dir, browser string, args []string) (string, error) {
	path := filepath.Join(dir, "browser.sh")
	line := "exec " + quote(browser)
	for _, a := range args {
		line += " " + quote(a)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+line+" \"$@\"\n"), 0o700); err != nil {
		return "", err
	}
	return path, os.Chmod(path, 0o700) // the file may have been there with other rights
}

// ShortcutPaths returns where to put the shortcut of a profile.
func ShortcutPaths(name string, desktop, menu bool) ([]string, error) {
	name = strings.TrimSpace(strings.Map(printable, strings.ReplaceAll(name, "/", "_"))) + ".desktop"
	var paths []string
	if desktop {
		// Without a desktop folder the answer is the home folder: no shortcut there.
		home, _ := os.UserHomeDir()
		if d := output("xdg-user-dir", "DESKTOP"); filepath.IsAbs(d) && filepath.Clean(d) != filepath.Clean(home) && fsx.Exists(d) {
			paths = append(paths, filepath.Join(d, name))
		}
	}
	if menu {
		paths = append(paths, filepath.Join(applications(), name))
	}
	return paths, nil
}

// entry writes a value of a .desktop file.
func entry(s string) string {
	return strings.ReplaceAll(strings.Map(printable, s), `\`, `\\`)
}

// command writes our command line for a .desktop file: quotes are kept, the rest is escaped.
func command(exe, args string) string {
	safe := strings.NewReplacer(`\`, `\\`, "$", `\$`, "`", "\\`", "%", "%%")
	return strings.TrimSpace(entry(`"` + safe.Replace(exe) + `" ` + safe.Replace(args)))
}

func desktopFile(s Shortcut, name string, more ...string) []byte {
	lines := append([]string{"[Desktop Entry]", "Type=Application", "Name=" + entry(name), "Comment=" + entry(s.Description),
		"Icon=" + entry(s.Icon), "Terminal=false", "X-Alveole-Args=" + entry(s.Args)}, more...)
	return []byte(strings.Join(lines, "\n") + "\n")
}

// CreateShortcut writes a .desktop file, and next to the icon the PNG version desktops expect.
func CreateShortcut(s Shortcut) error {
	if ico, err := fsx.Read(s.Icon); err == nil {
		if png := icon.Largest(ico); png != nil {
			s.Icon = strings.TrimSuffix(s.Icon, filepath.Ext(s.Icon)) + ".png"
			if err := fsx.WriteAtomic(s.Icon, png); err != nil {
				return err
			}
		}
	}
	name := strings.TrimSuffix(filepath.Base(s.Path), ".desktop")
	if err := fsx.WriteAtomic(s.Path, desktopFile(s, name, "Exec="+command(s.Target, s.Args), "Categories=Utility;")); err != nil {
		return err
	}
	if err := os.Chmod(s.Path, 0o755); err != nil {
		return err
	}
	if filepath.Dir(s.Path) != applications() {
		_ = exec.Command("gio", "set", s.Path, "metadata::trusted", "true").Run() // or GNOME shows it as a plain file
	}
	return nil
}

// ShortcutArgs reads back the arguments of a shortcut.
func ShortcutArgs(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		if v, ok := strings.CutPrefix(lines.Text(), "X-Alveole-Args="); ok {
			return strings.ReplaceAll(v, `\\`, `\`), nil
		}
	}
	return "", errors.New("not our shortcut")
}

// RefreshIcons asks the desktop to read the menu again.
func RefreshIcons() { _ = exec.Command("update-desktop-database", applications()).Run() }

// TagWindows does nothing: Claude sets the identity of its windows itself, and Wayland does not
// let another program change it.
func TagWindows([]int, Identity) (int, error) { return 0, nil }

// RegisterLinks prepares the entry that opens claude: links. It does not name the links yet: on
// Linux that would be enough to take them from Claude, without asking the user.
func RegisterLinks(exe, flags, icon string) error {
	if err := os.MkdirAll(applications(), 0o700); err != nil {
		return err
	}
	more := []string{"Exec=" + command(exe, flags+"link") + " %u", "NoDisplay=true"}
	if LinksActive() { // an update keeps the choice made before
		more = append(more, linkLine)
	}
	icon = strings.TrimSuffix(icon, filepath.Ext(icon)) + ".png"
	file := desktopFile(Shortcut{Icon: icon, Description: appName}, appName, more...)
	path := filepath.Join(applications(), linkFile)
	if err := fsx.WriteAtomic(path, file); err != nil {
		return err
	}
	RefreshIcons()
	return os.Chmod(path, 0o644)
}

// UnregisterLinks gives the links back to Claude and removes our declaration.
func UnregisterLinks() error {
	if LinksActive() {
		if err := exec.Command("xdg-mime", "default", claudeEntry, linkScheme).Run(); err != nil {
			return err
		}
	}
	err := os.Remove(filepath.Join(applications(), linkFile))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	RefreshIcons()
	return err
}

// LinksActive tells whether the user chose us for claude: links.
func LinksActive() bool { return output("xdg-mime", "query", "default", linkScheme) == linkFile }

// OpenLinkSettings makes the choice at once: there is no common settings page, and the user just
// asked for it.
func OpenLinkSettings() error {
	path := filepath.Join(applications(), linkFile)
	b, err := fsx.Read(path)
	if err != nil {
		return ErrUnsupported // not installed
	}
	if !strings.Contains(string(b), "\n"+linkLine+"\n") {
		if err := fsx.WriteAtomic(path, append(b, linkLine+"\n"...)); err != nil {
			return err
		}
		if err := os.Chmod(path, 0o644); err != nil {
			return err
		}
		RefreshIcons()
	}
	return exec.Command("xdg-mime", "default", linkFile, linkScheme).Run()
}

// OpenPage shows our page in a window of its own when possible.
func OpenPage(url string) error {
	if b := FindBrowser(); b != "" {
		return Start(b, []string{"--app=" + url, "--window-size=1080,760"}, CleanEnv(), "")
	}
	return Start("xdg-open", []string{url}, CleanEnv(), "")
}

// RestoreChrome does nothing yet: what Claude does with its extension once signed in could not
// be observed on Linux (docs/adr/0004).
func RestoreChrome(string) (bool, error) { return false, nil }

func dialog(zenity, kdialog, text string) (answer, shown bool) {
	for _, d := range [][]string{{"zenity", zenity, "--no-markup", "--title=" + appName, "--text=" + text}, {"kdialog", "--title", appName, kdialog, text}} {
		if exe, err := exec.LookPath(d[0]); err == nil {
			err = exec.Command(exe, d[1:]...).Run()
			var exit *exec.ExitError
			// 1 is "no" for both; anything else means that nothing could be shown.
			if err == nil || errors.As(err, &exit) && exit.ExitCode() == 1 {
				return err == nil, true
			}
		}
	}
	return false, false
}

// Alert shows an error when no page is open.
func Alert(text string) {
	fmt.Fprintln(os.Stderr, text)
	if _, shown := dialog("--warning", "--sorry", text); !shown {
		_ = exec.Command("notify-send", appName, text).Run()
	}
}

// Ask shows a yes or no question, in the terminal if there is no other way.
func Ask(text string) bool {
	if answer, shown := dialog("--question", "--yesno", text); shown {
		return answer
	}
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	fmt.Print(text, " [y/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "o" || line == "yes" || line == "oui"
}

// Language returns the language of the system, such as "fr_FR.UTF-8".
func Language() string {
	for _, v := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			return l
		}
	}
	return "en"
}
