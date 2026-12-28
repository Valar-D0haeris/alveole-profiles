package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	linkClass  = `Software\Classes\Alveole.Link`
	linkCaps   = `Software\Alveole\Capabilities`
	registered = `Software\RegisteredApplications`
	appName    = "Alvéole"
	chromeHost = "com.anthropic.claude_browser_extension"
	packages   = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	userChoice = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\claude\UserChoice`
)

var (
	// The suffix is a hash of the publisher: Anthropic's own package, and the one of the Microsoft Store.
	storePackage = regexp.MustCompile(`^(?:AnthropicPBC\.)?Claude_([0-9.]+)_[^_]*_[^_]*_(?:pzs8sxrjxfjjc|fnn82j28hfe8t)$`)
	usualClaude  = regexp.MustCompile(`(?i)\\(AnthropicClaude\\app-[^\\]+|WindowsApps\\[^\\]*Claude[^\\]*\\app)\\claude\.exe`)
)

func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}

// FindClaude returns the newest installed version. The usual installer wins a tie.
func FindClaude() (Claude, bool) {
	var best Claude
	consider := func(c Claude) {
		if _, err := os.Stat(c.Path); err == nil && (best.Path == "" || newer(c.Version, best.Version)) {
			best = c
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"), "AnthropicClaude", "app-*"))
	for _, d := range dirs {
		consider(Claude{filepath.Join(d, "claude.exe"), strings.TrimPrefix(filepath.Base(d), "app-")})
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, packages, registry.READ); err == nil {
		defer k.Close()
		names, _ := k.ReadSubKeyNames(-1)
		for _, n := range names {
			if m := storePackage.FindStringSubmatch(n); m != nil {
				consider(Claude{filepath.Join(readString(registry.CURRENT_USER, packages+`\`+n, "PackageRootFolder"), "app", "Claude.exe"), m[1]})
			}
		}
	}
	return best, best.Path != ""
}

// MainAppData is the data folder of the usual Claude.
func MainAppData() string { return filepath.Join(os.Getenv("APPDATA"), "Claude") }

// DataDir is where Alvéole keeps the profiles.
func DataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Alveole") }

func readString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return s
}

// Processes lists the programs of this user, with their command line.
func Processes() ([]Process, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var list []Process
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if args := commandLine(e.ProcessID); args != "" {
			list = append(list, Process{int(e.ProcessID), windows.UTF16ToString(e.ExeFile[:]), args})
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return list, nil
}

func commandLine(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "" // another user's program, or one that just ended
	}
	defer windows.CloseHandle(h)
	var size uint32
	_ = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size < uint32(unsafe.Sizeof(windows.NTUnicodeString{})) {
		return ""
	}
	buffer := make([]uintptr, size/8+1)
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buffer[0]), size, &size) != nil {
		return ""
	}
	return (*windows.NTUnicodeString)(unsafe.Pointer(&buffer[0])).String()
}

// IsUsual recognises the main process of the usual Claude, not a profile nor the
// Claude Code engine it runs.
func IsUsual(args string) bool {
	return !IsHelper(args) && !strings.Contains(args, "--user-data-dir") && usualClaude.MatchString(args)
}

// Close asks these programs to quit, then ends those that only hide in the notification area.
func Close(pids []int) error {
	for _, h := range windowsOf(pids) {
		_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW").Call(uintptr(h), 0x10, 0, 0)
	}
	handles := map[int]windows.Handle{}
	for _, p := range pids {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(p)); err == nil {
			handles[p] = h
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for pid, h := range handles {
		defer windows.CloseHandle(h)
		left := max(0, time.Until(deadline).Milliseconds())
		if r, _ := windows.WaitForSingleObject(h, uint32(left)); r == windows.WAIT_OBJECT_0 {
			continue
		}
		if err := windows.TerminateProcess(h, 0); err != nil {
			return err
		}
		if r, _ := windows.WaitForSingleObject(h, 5000); r != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("process %d does not stop", pid)
		}
	}
	return nil
}

// Start runs a program on its own: it outlives us.
func Start(exe string, args, env []string, dir string) error {
	c := exec.Command(exe, args...)
	c.Env, c.Dir = env, dir
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// Terminal opens Claude Code in a new console. The name travels by environment, never as code;
// the id is only made of a-z, 0-9 and dashes.
func Terminal(id, name, _ string, env []string, dir string) error {
	_, err := console([]string{powershell(), "-NoLogo", "-NoExit", "-ExecutionPolicy", "Bypass", "-Command",
		"$Host.UI.RawUI.WindowTitle = 'Claude Code - ' + $env:ALVEOLE_NAME; claude " + Marker(id)}, append(env, "ALVEOLE_NAME="+name), dir)
	return err
}

func powershell() string {
	return filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
}

// console starts a program in its own window. os/exec cannot: it always connects the input to
// something, the null device by default, and the program would see the end of its input at once.
func console(args, env []string, dir string) (int, error) {
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}
	folder, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	env = slices.Clone(env)
	slices.SortFunc(env, func(a, b string) int { return strings.Compare(strings.ToUpper(a), strings.ToUpper(b)) })
	var block []uint16
	for _, e := range env {
		u, err := windows.UTF16FromString(e)
		if err != nil {
			return 0, err
		}
		block = append(block, u...)
	}
	block = append(block, 0)
	si := &windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, line, nil, nil, false, windows.CREATE_NEW_CONSOLE|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], folder, si, &pi); err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	_ = windows.CloseHandle(pi.Process)
	return int(pi.ProcessId), nil
}

// FindBrowser returns a browser that accepts a separate data folder.
func FindBrowser() string {
	for _, exe := range []string{"chrome.exe", "msedge.exe", "brave.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			path := strings.Trim(readString(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+exe, ""), `"`)
			if _, err := os.Stat(path); path != "" && err == nil {
				return path
			}
		}
	}
	return ""
}

// BrowserRelay writes the small script Claude Code calls to open its sign-in page.
func BrowserRelay(dir, browser string, args []string) (string, error) {
	path := filepath.Join(dir, "browser.cmd")
	line := `start "" "` + browser + `"`
	for _, a := range args {
		if name, value, ok := strings.Cut(a, "="); ok {
			a = name + `="` + value + `"`
		}
		line += " " + a
	}
	return path, os.WriteFile(path, []byte("@echo off\r\nchcp 65001 >nul\r\n"+line+" %*\r\n"), 0o600)
}

// ShortcutPaths returns where to put the shortcut of a profile.
func ShortcutPaths(name string, desktop, menu bool) ([]string, error) {
	name = strings.TrimSpace(regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`).ReplaceAllString(name, "_"))
	var paths []string
	if desktop {
		d, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
		if err != nil {
			return nil, err
		}
		paths = append(paths, filepath.Join(d, name+".lnk"))
	}
	if menu {
		d, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
		if err != nil {
			return nil, err
		}
		paths = append(paths, filepath.Join(d, appName, name+".lnk"))
	}
	return paths, nil
}

func setValues(path string, values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range values {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return nil
}

// RegisterLinks declares us as able to open claude: links. Windows keeps the choice for the user.
func RegisterLinks(exe, flags, icon string) error {
	return errors.Join(
		setValues(linkClass, map[string]string{"": "URL:Claude", "URL Protocol": ""}),
		setValues(linkClass+`\DefaultIcon`, map[string]string{"": icon + ",0"}),
		setValues(linkClass+`\Application`, map[string]string{"ApplicationName": appName, "ApplicationIcon": icon + ",0"}),
		setValues(linkClass+`\shell\open\command`, map[string]string{"": `"` + exe + `" ` + flags + `link "%1"`}),
		setValues(linkCaps, map[string]string{"ApplicationName": appName, "ApplicationDescription": appName, "ApplicationIcon": icon + ",0"}),
		setValues(linkCaps+`\URLAssociations`, map[string]string{"claude": "Alveole.Link"}),
		setValues(registered, map[string]string{appName: linkCaps}),
	)
}

func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	names, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := deleteTree(path + `\` + n); err != nil {
			return err
		}
	}
	return registry.DeleteKey(registry.CURRENT_USER, path)
}

// UnregisterLinks removes only our own keys.
func UnregisterLinks() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, registered, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		if err = k.DeleteValue(appName); errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
	}
	return errors.Join(err, deleteTree(linkClass), deleteTree(`Software\Alveole`))
}

// LinksActive tells whether the user chose us for claude: links.
func LinksActive() bool {
	return readString(registry.CURRENT_USER, userChoice, "ProgId") == "Alveole.Link"
}

// OpenLinkSettings shows the page where the user makes that choice.
func OpenLinkSettings() error { return shellOpen("ms-settings:defaultapps") }

func shellOpen(target string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, t, nil, nil, windows.SW_SHOWNORMAL)
}

// OpenPage shows our page in a window of its own when possible.
func OpenPage(url string) error {
	if b := FindBrowser(); b != "" {
		return Start(b, []string{"--app=" + url, "--window-size=1080,760"}, CleanEnv(), "")
	}
	return shellOpen(url)
}

// RestoreChrome gives the Chrome extension back to the usual Claude. Each Claude that starts
// takes its place; the extension would then point at the folder of a profile.
func RestoreChrome(profiles string) (bool, error) {
	usual := filepath.Join(MainAppData(), "ChromeNativeHost", chromeHost+".json")
	if _, err := os.Stat(usual); err != nil {
		return false, nil
	}
	changed := false
	for _, b := range []string{`Google\Chrome`, `Microsoft\Edge`} {
		key := `Software\` + b + `\NativeMessagingHosts\` + chromeHost
		now := readString(registry.CURRENT_USER, key, "")
		if now == "" || !strings.HasPrefix(strings.ToLower(filepath.Clean(now)), strings.ToLower(filepath.Clean(profiles))+`\`) {
			continue
		}
		if err := setValues(key, map[string]string{"": usual}); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

func messageBox(text string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(strings.ReplaceAll(text, "\x00", ""))
	c, _ := windows.UTF16PtrFromString(appName)
	r, _ := windows.MessageBox(0, t, c, flags|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
	return r
}

// Alert shows an error when no page is open.
func Alert(text string) { messageBox(text, windows.MB_ICONWARNING) }

// Ask shows a yes or no question.
func Ask(text string) bool { return messageBox(text, windows.MB_ICONQUESTION|windows.MB_YESNO) == 6 }

// Language returns the language of the system, such as "fr-FR".
func Language() string {
	l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(l) == 0 {
		return "en"
	}
	return l[0]
}
