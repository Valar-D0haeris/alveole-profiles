// Package platform is everything that differs between Windows, Linux and macOS.
package platform

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

// ErrUnsupported marks what is not written yet for this system.
var ErrUnsupported = errors.New("not supported on this system yet")

// Claude is an installed Claude Desktop.
type Claude struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// Process is a running program.
type Process struct {
	PID  int
	Name string
	Args string // full command line
}

// Shortcut opens a profile, or the application itself.
type Shortcut struct {
	Path, Target, Args, Icon, Description, AppID string
}

// Identity gives the windows of a profile their own place in the taskbar.
type Identity struct{ AppID, Command, Icon, Name string }

// IsProfile tells whether a command line runs Claude or a browser on this data folder.
func IsProfile(args, dir string) bool {
	return regexp.MustCompile(`(?i)--user-data-dir="?` + regexp.QuoteMeta(dir) + `(?:"|\s|$)`).MatchString(args)
}

// IsHelper tells a helper process from the main one.
func IsHelper(args string) bool { return strings.Contains(args, "--type=") }

// Marker ends the command line of the terminal of a profile, so we know it is in use.
func Marker(id string) string { return "# alveole:" + id }

// CleanEnv removes what a Claude started from another Claude would inherit:
// its session, its API key or its folder.
func CleanEnv() []string {
	var env []string
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		if strings.HasPrefix(name, "CLAUDE") || strings.HasPrefix(name, "ANTHROPIC") || name == "ELECTRON_RUN_AS_NODE" {
			continue
		}
		env = append(env, v)
	}
	return env
}
