//go:build !windows && !linux

package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

// macOS comes next (docs/adr/0001). The engine already runs there.

func configDir() string { d, _ := os.UserConfigDir(); return d }

// FindClaude returns the newest installed version.
func FindClaude() (Claude, bool) { return Claude{}, false }

// MainAppData is the data folder of the usual Claude.
func MainAppData() string { return filepath.Join(configDir(), "Claude") }

// DataDir is where Alvéole keeps the profiles.
func DataDir() string { return filepath.Join(configDir(), "Alveole") }

// Processes lists the programs of this user, with their command line.
func Processes() ([]Process, error) { return nil, ErrUnsupported }

// IsUsual recognises the main process of the usual Claude.
func IsUsual(string) bool { return false }

// Close asks these programs to quit.
func Close([]int) error { return ErrUnsupported }

// Start runs a program on its own.
func Start(string, []string, []string, string) error { return ErrUnsupported }

// Terminal opens Claude Code in a new console.
func Terminal(string, string, string, []string, string) error { return ErrUnsupported }

// FindBrowser returns a browser that accepts a separate data folder.
func FindBrowser() string { return "" }

// BrowserRelay writes the small script Claude Code calls to open its sign-in page.
func BrowserRelay(string, string, []string) (string, error) { return "", ErrUnsupported }

// CreateShortcut writes a shortcut.
func CreateShortcut(Shortcut) error { return ErrUnsupported }

// ShortcutArgs reads back the arguments of a shortcut.
func ShortcutArgs(string) (string, error) { return "", ErrUnsupported }

// ShortcutPaths returns where to put the shortcut of a profile.
func ShortcutPaths(string, bool, bool) ([]string, error) { return nil, ErrUnsupported }

// RefreshIcons asks the desktop to read the icons again.
func RefreshIcons() {}

// TagWindows gives the windows of these processes the identity of a profile.
func TagWindows([]int, Identity) (int, error) { return 0, ErrUnsupported }

// RegisterLinks declares us as able to open claude: links.
func RegisterLinks(string, string, string) error { return ErrUnsupported }

// UnregisterLinks removes only our own declaration.
func UnregisterLinks() error { return ErrUnsupported }

// LinksActive tells whether the user chose us for claude: links.
func LinksActive() bool { return false }

// OpenLinkSettings shows the page where the user makes that choice.
func OpenLinkSettings() error { return ErrUnsupported }

// OpenPage shows our page.
func OpenPage(string) error { return ErrUnsupported }

// RestoreChrome gives the Chrome extension back to the usual Claude.
func RestoreChrome(string) (bool, error) { return false, nil }

// Alert shows an error when no page is open.
func Alert(text string) { fmt.Fprintln(os.Stderr, text) }

// Ask shows a yes or no question.
func Ask(string) bool { return false }

// Language returns the language of the system.
func Language() string { return os.Getenv("LANG") }
