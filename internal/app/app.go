// Package app is what the user can do, whatever the interface.
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Valar-D0haeris/alveole/internal/engine"
	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"github.com/Valar-D0haeris/alveole/internal/i18n"
	"github.com/Valar-D0haeris/alveole/internal/icon"
	"github.com/Valar-D0haeris/alveole/internal/platform"
	"github.com/Valar-D0haeris/alveole/internal/profile"
)

// Error is a problem we can explain to the user.
type Error struct{ Key, Arg string }

func (e Error) Error() string { return strings.TrimSpace(e.Key + " " + e.Arg) }

// Explain turns any error into one the page can translate.
func Explain(err error) Error {
	var known Error
	if errors.As(err, &known) {
		return known
	}
	for target, key := range map[error]string{
		profile.ErrUnknown: "err.profile", engine.ErrMainOpen: "err.mainOpen", engine.ErrDisk: "err.disk", engine.ErrFormat: "err.format",
		engine.ErrNoBackup: "err.noBackup", icon.ErrPicture: "err.picture", platform.ErrUnsupported: "err.unsupported",
	} {
		if errors.Is(err, target) {
			return Error{Key: key}
		}
	}
	return Error{"err.unknown", err.Error()}
}

// App works on one data folder.
type App struct {
	Dir      profile.Dir
	Exe      string
	Language string
	Engine   *engine.Engine
}

// New prepares the application. The folder may be the one of the former PowerShell version.
func New(dir, exe string) *App {
	home, _ := os.UserHomeDir()
	a := &App{Dir: profile.Dir(dir), Exe: exe, Language: platform.Language()}
	a.Engine = &engine.Engine{
		Dir: a.Dir, MainAppData: platform.MainAppData(), ClaudeHome: filepath.Join(home, ".claude"),
		HivePath: filepath.Join(home, ".claude", "ruche", "etat.json"),
		IsOpen:   func(id string) (bool, error) { p, err := a.pids(id); return len(p) > 0, err },
		IsMainOpen: func() (bool, error) {
			p, err := usualPIDs()
			return len(p) > 0, err
		},
	}
	return a
}

func (a *App) sub(id, name string) string {
	return filepath.Join(string(a.Dir), "profiles", id, name)
}

// Log never receives a link: it may hold a sign-in code.
func (a *App) Log(format string, args ...any) {
	path := filepath.Join(string(a.Dir), "launch.log")
	if i, err := os.Stat(path); err == nil && i.Size() > 1<<20 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

func usualPIDs() ([]int, error) {
	list, err := platform.Processes()
	var pids []int
	for _, p := range list {
		if platform.IsUsual(p.Args) {
			pids = append(pids, p.PID)
		}
	}
	return pids, err
}

func (a *App) pids(id string) ([]int, error) {
	list, err := platform.Processes()
	var pids []int
	for _, p := range list {
		if !platform.IsHelper(p.Args) && platform.IsProfile(p.Args, a.sub(id, "desktop")) {
			pids = append(pids, p.PID)
		}
	}
	return pids, err
}

// View is a profile as the page shows it.
type View struct {
	profile.Profile
	Running bool `json:"running"`
}

// State is everything the main page shows.
type State struct {
	Profiles    []View `json:"profiles"`
	Claude      string `json:"claude"`
	LinksActive bool   `json:"linksActive"`
	UsualOpen   bool   `json:"usualOpen"`
}

// State reads the current situation.
func (a *App) State() (State, error) {
	list, err := a.Dir.List()
	if err != nil {
		return State{}, err
	}
	processes, err := platform.Processes()
	if err != nil {
		return State{}, err
	}
	claude, _ := platform.FindClaude()
	s := State{Profiles: []View{}, Claude: claude.Version, LinksActive: platform.LinksActive()}
	for _, p := range list {
		s.Profiles = append(s.Profiles, View{p, slices.ContainsFunc(processes, func(q platform.Process) bool {
			return platform.IsProfile(q.Args, a.sub(p.ID, "desktop"))
		})})
	}
	s.UsualOpen = slices.ContainsFunc(processes, func(q platform.Process) bool { return platform.IsUsual(q.Args) })
	return s, nil
}

// Change is what the user typed for a profile.
type Change struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Note      string   `json:"note"`
	Color     string   `json:"color"`
	WorkDir   string   `json:"workDir"`
	Picture   []byte   `json:"picture"` // new picture, if any
	IconType  string   `json:"iconType"`
	Desktop   bool     `json:"desktop"`
	StartMenu bool     `json:"startMenu"`
	Projects  []string `json:"projects"` // nil keeps the current choice
}

// Save creates or changes a profile, its icon and its shortcuts.
func (a *App) Save(c Change) (profile.Profile, error) {
	if c.Name = strings.TrimSpace(c.Name); c.Name == "" || utf8.RuneCountInString(c.Name) > 60 {
		return profile.Profile{}, Error{Key: "err.name"}
	}
	if _, err := icon.Color(c.Color); err != nil {
		return profile.Profile{}, Error{Key: "err.color"}
	}
	if c.WorkDir = strings.Trim(strings.TrimSpace(c.WorkDir), `"`); c.WorkDir != "" {
		if i, err := os.Stat(c.WorkDir); err != nil || !i.IsDir() {
			return profile.Profile{}, Error{Key: "err.folder"}
		}
	}
	var picture []byte
	if c.IconType == "picture" && len(c.Picture) > 0 {
		var err error
		if picture, err = icon.Picture(c.Picture); err != nil {
			return profile.Profile{}, err
		}
	}
	var saved profile.Profile
	err := a.Dir.Update(func(list []profile.Profile) ([]profile.Profile, error) {
		i := slices.IndexFunc(list, func(p profile.Profile) bool { return p.ID == c.ID })
		if i < 0 {
			if c.ID != "" {
				return nil, profile.ErrUnknown
			}
			list = append(list, profile.Profile{ID: a.Dir.NewID(c.Name, list), Created: time.Now().Format(time.RFC3339)})
			i = len(list) - 1
		}
		p := &list[i]
		dir, err := a.Dir.Path(p.ID)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		p.Name, p.Note, p.Color, p.WorkDir, p.Desktop, p.StartMenu = c.Name, c.Note, c.Color, c.WorkDir, c.Desktop, c.StartMenu
		if c.Projects != nil {
			p.Projects = c.Projects
			p.Shared = p.Shared || len(c.Projects) > 0
		}
		p.IconPath = filepath.Join(dir, "icon.ico")
		switch {
		case picture != nil:
			p.IconType = "picture"
			err = fsx.WriteAtomic(p.IconPath, picture)
		case c.IconType == "picture" && p.IconType == "picture" && fsx.Exists(p.IconPath):
		default:
			p.IconType = "initials"
			var b []byte
			if b, err = icon.Profile(p.Name, p.Color); err == nil {
				err = fsx.WriteAtomic(p.IconPath, b)
			}
		}
		if err != nil {
			return nil, err
		}
		if err := a.shortcuts(p); err != nil {
			return nil, err
		}
		saved = *p
		return list, nil
	})
	platform.RefreshIcons()
	return saved, err
}

// flags are needed by our shortcuts when the data is not in the default folder.
func (a *App) flags() string {
	if string(a.Dir) == platform.DataDir() {
		return ""
	}
	return `--root "` + string(a.Dir) + `" `
}

func (a *App) launchArgs(id string) string { return a.flags() + "launch " + id }

var shortcutPaths = platform.ShortcutPaths // replaced by the tests

const menuFolder = "Alvéole"

// opens recognises our shortcuts to a profile, those of the PowerShell version included.
func (a *App) opens(args, id string) bool {
	return args == a.launchArgs(id) || strings.Contains(args, "Launch-Claude.ps1") && strings.HasSuffix(strings.TrimSpace(args), " -Profile "+id)
}

// removeShortcut also removes our folder of the menu once empty, never another one.
func removeShortcut(path string) {
	if dir := filepath.Dir(path); os.Remove(path) == nil && filepath.Base(dir) == menuFolder {
		_ = os.Remove(dir) // fails, as wanted, when it is not empty
	}
}

func (a *App) removeShortcuts(p *profile.Profile) {
	for _, path := range p.Shortcuts {
		// Only a shortcut that opens this profile, not a file that took its name.
		if args, err := platform.ShortcutArgs(path); err == nil && a.opens(args, p.ID) {
			removeShortcut(path)
		}
	}
	p.Shortcuts = []string{}
}

func (a *App) shortcuts(p *profile.Profile) error {
	a.removeShortcuts(p)
	paths, err := shortcutPaths("Claude – "+p.Name, p.Desktop, p.StartMenu)
	if err != nil {
		return err
	}
	for _, path := range paths {
		for i := 2; fsx.Exists(path); i++ { // two profiles may have the same name
			ext := filepath.Ext(path)
			path = regexp.MustCompile(`( \(\d+\))?$`).ReplaceAllString(strings.TrimSuffix(path, ext), "") + fmt.Sprintf(" (%d)", i) + ext
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := platform.CreateShortcut(platform.Shortcut{Path: path, Target: a.Exe, Args: a.launchArgs(p.ID), Icon: p.IconPath, Description: i18n.T(a.Language, "shortcutOpens", p.Name), AppID: "Alveole." + p.ID}); err != nil {
			return err
		}
		p.Shortcuts = append(p.Shortcuts, path)
	}
	return nil
}

// Delete erases a profile and its data. Nothing may be using it.
func (a *App) Delete(id string) error {
	dir, err := a.Dir.Path(id)
	if err != nil {
		return err
	}
	p, err := a.Dir.Get(id)
	if err != nil {
		return err
	}
	// Programs take a moment to end, and ours looks after a profile a little longer.
	for start := time.Now(); ; time.Sleep(300 * time.Millisecond) {
		users, others, err := a.users(id, dir)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			break
		}
		if waited := time.Since(start); waited > 8*time.Second || others && waited > 2*time.Second {
			return Error{"err.inUse", strings.Join(users, ", ")}
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	a.removeShortcuts(&p)
	return a.Dir.Update(func(list []profile.Profile) ([]profile.Profile, error) {
		return slices.DeleteFunc(list, func(q profile.Profile) bool { return q.ID == id }), nil
	})
}

// users names the programs that use a profile, and tells whether one of them is not ours.
func (a *App) users(id, dir string) (names []string, others bool, err error) {
	processes, err := platform.Processes()
	if err != nil {
		return nil, false, err
	}
	for _, q := range processes {
		line := strings.Trim(strings.TrimSpace(q.Args), `"`)
		ours := strings.HasSuffix(line, " launch "+id)
		if !ours && !strings.HasSuffix(line, platform.Marker(id)) && !strings.Contains(strings.ToLower(line), strings.ToLower(dir+string(filepath.Separator))) {
			continue
		}
		others = others || !ours
		if !slices.Contains(names, q.Name) {
			names = append(names, q.Name)
		}
	}
	sort.Strings(names)
	return names, others, nil
}

var linkFormat = regexp.MustCompile(`^claude://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+$`)

// CheckLink accepts only plain links: they come from web pages.
func CheckLink(link string) error {
	if len(link) > 8000 || !linkFormat.MatchString(link) {
		return Error{Key: "err.link"}
	}
	return nil
}

// start opens Claude. An empty id is the usual one.
func (a *App) start(id, link string) (platform.Claude, error) {
	claude, ok := platform.FindClaude()
	if !ok {
		return claude, Error{Key: "err.noClaude"}
	}
	var args []string
	env := platform.CleanEnv()
	if id != "" {
		p, err := a.Dir.Get(id)
		if err != nil {
			return claude, err
		}
		for _, d := range []string{"desktop", "code"} {
			if err := os.MkdirAll(a.sub(id, d), 0o700); err != nil {
				return claude, err
			}
		}
		args = append(args, "--user-data-dir="+a.sub(id, "desktop"))
		if !p.Shared {
			env = append(env, "CLAUDE_CONFIG_DIR="+a.sub(id, "code"))
		}
	}
	if link != "" {
		if err := CheckLink(link); err != nil {
			return claude, err
		}
		args = append(args, "--", link) // never read as an option
	}
	return claude, platform.Start(claude.Path, args, env, filepath.Dir(claude.Path))
}

// Launch opens a profile, then stays a moment to look after its windows and its first sign-in.
func (a *App) Launch(id string) error {
	p, err := a.Dir.Get(id)
	if err != nil {
		return err
	}
	open, err := a.pids(id)
	if err != nil {
		return err
	}
	signIn := false
	if p.Shared && len(open) == 0 {
		// A failed sync must never prevent Claude from opening.
		r, err := a.Engine.ToProfile(id)
		signIn = r.Reason == engine.SignedOut && len(p.Projects) > 0
		a.Log("%s  projects  %+v  %v", id, r, err)
	}
	claude, err := a.start(id, "")
	if err != nil {
		return err
	}
	if err := a.Dir.Edit(id, func(p *profile.Profile) { p.Launched = time.Now().Format(time.RFC3339) }); err != nil {
		return err
	}
	a.Log("%s  opened  Claude %s", id, claude.Version)
	a.follow(p)
	if signIn {
		a.waitForSignIn(p)
	}
	return nil
}

func (a *App) follow(p profile.Profile) {
	identity := platform.Identity{AppID: "Alveole." + p.ID, Command: `"` + a.Exe + `" ` + a.launchArgs(p.ID), Icon: p.IconPath, Name: "Claude – " + p.Name}
	end := time.Now().Add(45 * time.Second)
	tagged, seen := false, false
	for time.Now().Before(end) {
		time.Sleep(700 * time.Millisecond)
		if back, _ := platform.RestoreChrome(filepath.Join(string(a.Dir), "profiles")); back {
			a.Log("%s  chrome  extension given back", p.ID)
		}
		pids, err := a.pids(p.ID)
		if err == nil && len(pids) == 0 && seen {
			return // closed by the user
		}
		if err != nil || len(pids) == 0 {
			continue
		}
		seen = true
		if n, _ := platform.TagWindows(pids, identity); n > 0 && !tagged {
			tagged, end = true, time.Now().Add(12*time.Second)
		}
	}
}

// waitForSignIn offers to reopen a new profile: projects can only be added while it is closed.
func (a *App) waitForSignIn(p profile.Profile) {
	for end := time.Now().Add(20 * time.Minute); time.Now().Before(end); time.Sleep(4 * time.Second) {
		if pids, err := a.pids(p.ID); err != nil || len(pids) == 0 {
			return
		}
		s, err := engine.ReadStore(a.sub(p.ID, "desktop"), p.ID)
		if err != nil || s.OrgDir == "" {
			continue
		}
		time.Sleep(35 * time.Second) // Claude writes the sign-in to disk
		if !platform.Ask(i18n.T(a.Language, "loginReady", p.Name)) {
			return
		}
		pids, err := a.pids(p.ID)
		if err == nil {
			err = platform.Close(pids)
		}
		if err == nil {
			err = platform.Start(a.Exe, []string{"--root", string(a.Dir), "launch", p.ID}, os.Environ(), "")
		}
		if err != nil {
			a.Log("%s  reopen  %v", p.ID, err)
		}
		return
	}
}

// OpenProfiles lists the profiles a link could be meant for, the latest first.
func (a *App) OpenProfiles() ([]View, error) {
	s, err := a.State()
	list := slices.DeleteFunc(s.Profiles, func(v View) bool { return !v.Running })
	sort.SliceStable(list, func(i, j int) bool { return list[i].Launched > list[j].Launched })
	return list, err
}

// SendLink gives a claude: link to a profile, or to the usual Claude.
func (a *App) SendLink(id, link string) error {
	if err := CheckLink(link); err != nil {
		return err
	}
	_, err := a.start(id, link)
	a.Log("link  sent to %q  %v", id, err)
	return err
}

func (a *App) browserArgs(id string) []string {
	return []string{"--user-data-dir=" + a.sub(id, "web"), "--no-first-run", "--no-default-browser-check"}
}

// Web opens claude.ai in the browser of a profile.
func (a *App) Web(id string) error {
	if _, err := a.Dir.Get(id); err != nil {
		return err
	}
	browser := platform.FindBrowser()
	if browser == "" {
		return Error{Key: "err.noBrowser"}
	}
	return platform.Start(browser, append(a.browserArgs(id), "https://claude.ai/"), platform.CleanEnv(), "")
}

// Terminal opens Claude Code with the account of a profile.
func (a *App) Terminal(id string) error {
	p, err := a.Dir.Get(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.sub(id, "code"), 0o700); err != nil {
		return err
	}
	env := append(platform.CleanEnv(), "CLAUDE_CONFIG_DIR="+a.sub(id, "code"))
	if browser := platform.FindBrowser(); browser != "" {
		relay, err := platform.BrowserRelay(filepath.Dir(a.sub(id, "web")), browser, a.browserArgs(id))
		if err != nil {
			return err
		}
		env = append(env, "BROWSER="+relay)
	}
	dir := p.WorkDir
	if dir == "" || !fsx.Exists(dir) {
		dir, _ = os.UserHomeDir()
	}
	return platform.Terminal(p.ID, p.Name, filepath.Dir(a.sub(id, "code")), env, dir)
}

// withUsualClosed closes the usual Claude, does the work, and opens it again whatever happens.
func (a *App) withUsualClosed(work func() error) error {
	pids, err := usualPIDs()
	if err != nil {
		return err
	}
	if len(pids) == 0 {
		return work()
	}
	err = platform.Close(pids)
	if err == nil {
		err = work()
	}
	if left, _ := usualPIDs(); len(left) == 0 {
		_, serr := a.start("", "")
		err = errors.Join(err, serr)
	}
	return err
}

// Sync brings the work of the profiles back into the usual Claude.
func (a *App) Sync() (r engine.Result, err error) {
	err = a.withUsualClosed(func() error { r, err = a.Engine.ToMain(); return err })
	a.Log("sync  to the usual Claude  %+v  %v", r, err)
	return r, err
}

// Undo cancels the last Sync.
func (a *App) Undo() error {
	err := a.withUsualClosed(a.Engine.UndoMain)
	a.Log("sync  undone  %v", err)
	return err
}

// Install copies the program to a stable place and declares it to the system.
func (a *App) Install() error {
	dir := filepath.Join(string(a.Dir), "app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	exe := filepath.Join(dir, "alveole"+filepath.Ext(a.Exe))
	if !strings.EqualFold(exe, a.Exe) {
		if fsx.Exists(exe) { // a running program can be renamed, not replaced
			_ = os.Remove(exe + ".old")
			if err := os.Rename(exe, exe+".old"); err != nil {
				return err
			}
		}
		if err := fsx.Copy(a.Exe, exe); err != nil {
			return err
		}
		if err := os.Chmod(exe, 0o700); err != nil {
			return err
		}
		a.Exe = exe
	}
	b, err := icon.App()
	if err != nil {
		return err
	}
	ico := filepath.Join(dir, "alveole.ico")
	if err := fsx.WriteAtomic(ico, b); err != nil {
		return err
	}
	paths, err := shortcutPaths("Alvéole", true, true)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := platform.CreateShortcut(platform.Shortcut{Path: path, Target: exe, Args: strings.TrimSpace(a.flags()), Icon: ico, Description: "Alvéole", AppID: "Alveole"}); err != nil {
			return err
		}
	}
	record, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	if err := fsx.WriteAtomic(filepath.Join(dir, "shortcuts.json"), record); err != nil {
		return err
	}
	return platform.RegisterLinks(exe, a.flags(), ico)
}

// Uninstall removes the program from the system. The profiles stay.
func (a *App) Uninstall() error {
	err := platform.UnregisterLinks()
	var paths []string
	if b, rerr := fsx.Read(filepath.Join(string(a.Dir), "app", "shortcuts.json")); rerr == nil {
		_ = json.Unmarshal(b, &paths)
	}
	for _, p := range paths {
		if args, aerr := platform.ShortcutArgs(p); aerr == nil && args == strings.TrimSpace(a.flags()) {
			removeShortcut(p)
		}
	}
	return errors.Join(err, a.Dir.Update(func(list []profile.Profile) ([]profile.Profile, error) {
		for i := range list {
			a.removeShortcuts(&list[i])
		}
		return list, nil
	}))
}
