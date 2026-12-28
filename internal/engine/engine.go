package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"github.com/Valar-D0haeris/alveole/internal/profile"
)

// Reasons why a profile was left as it is.
const (
	NoProject = "no-project"
	Open      = "open"
	SignedOut = "signed-out"
)

const usual = "" // name of the usual Claude; a profile id is never empty

// ErrMainOpen means the usual Claude runs: it would overwrite our changes.
var ErrMainOpen = errors.New("the usual Claude is open")

// Engine knows where each Claude keeps its data.
type Engine struct {
	Dir         profile.Dir
	MainAppData string // data folder of the usual Claude
	ClaudeHome  string // ~/.claude, shared by every profile that shares projects
	HivePath    string // optional
	IsOpen      func(profileID string) (bool, error)
	IsMainOpen  func() (bool, error)
}

// Result counts what changed.
type Result struct {
	Reason       string `json:"reason"`
	Added        int    `json:"added"`
	Updated      int    `json:"updated"`
	Removed      int    `json:"removed"`
	Environments int    `json:"environments"`
}

func (r *Result) count(actions []action) {
	for _, a := range actions {
		switch a.kind {
		case add:
			r.Added++
		case update:
			r.Updated++
		case remove:
			r.Removed++
		default:
			r.Environments++
		}
	}
}

// Project can be shown in a profile.
type Project struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Root     string `json:"root"`
	Sessions int    `json:"sessions"`
	Isolated bool   `json:"isolated"`
}

type state struct {
	unlock   func()
	hive     *hive
	main     *Store
	profiles []profile.Profile
	stores   map[string]*Store
}

func (e *Engine) desktop(id string) string {
	return filepath.Join(string(e.Dir), "profiles", id, "desktop")
}

func (e *Engine) load(profileID string) (*state, error) {
	if err := os.MkdirAll(string(e.Dir), 0o700); err != nil {
		return nil, err
	}
	unlock, err := fsx.Lock(filepath.Join(string(e.Dir), "sync.lock"))
	if err != nil {
		return nil, err
	}
	s := &state{unlock: unlock, stores: map[string]*Store{}}
	if s.hive, err = readHive(e.HivePath); err == nil {
		if s.profiles, err = e.Dir.List(); err == nil {
			s.main, err = ReadStore(e.MainAppData, usual)
		}
	}
	for _, p := range s.profiles {
		if err != nil {
			break
		}
		if p.Shared || p.ID == profileID {
			s.stores[p.ID], err = ReadStore(e.desktop(p.ID), p.ID)
		}
	}
	if err != nil {
		unlock()
		return nil, err
	}
	return s, nil
}

func (s *state) others(id string) []*Store {
	var list []*Store
	for _, p := range s.profiles {
		if st := s.stores[p.ID]; st != nil && p.Shared && p.ID != id {
			list = append(list, st)
		}
	}
	return list
}

// Projects lists what can be shared. The profile id may be empty.
func (e *Engine) Projects(profileID string) ([]Project, error) {
	s, err := e.load(profileID)
	if err != nil {
		return nil, err
	}
	defer s.unlock()
	account := ""
	if st := s.stores[profileID]; st != nil {
		account = st.Current
	}
	found, sessions := map[string]*Project{}, map[string]map[string]bool{}
	see := func(key, root string) {
		if found[key] == nil {
			name := s.hive.projectName(key)
			if name == "" {
				name = root[strings.LastIndexAny(root, `\/`)+1:]
			}
			found[key] = &Project{Key: key, Name: name, Root: root, Isolated: account != "" && s.hive.blocked(account, key)}
			sessions[key] = map[string]bool{}
		}
	}
	stores := []*Store{s.main}
	for _, p := range s.profiles {
		if st := s.stores[p.ID]; st != nil {
			stores = append(stores, st)
		}
	}
	for _, st := range stores {
		for _, c := range st.Cards {
			see(c.Key, c.Root)
			if !c.Archived {
				sessions[c.Key][c.ID] = true
			}
		}
		for _, p := range st.Presets() {
			see(p.Key, p.Root)
		}
	}
	list := []Project{}
	for key, p := range found {
		if p.Sessions = len(sessions[key]); fsx.Exists(p.Root) {
			list = append(list, *p)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := strings.ToLower(list[i].Name), strings.ToLower(list[j].Name)
		return a < b || a == b && list[i].Key < list[j].Key
	})
	return list, nil
}

func (e *Engine) transcripts() map[string]bool {
	found := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(globEscape(filepath.Join(e.ClaudeHome, "projects")), "*", "*.jsonl"))
	for _, f := range files {
		found[strings.TrimSuffix(filepath.Base(f), ".jsonl")] = true
	}
	return found
}

// adopt moves the conversations of sessions born before the profile shared anything.
func (e *Engine) adopt(st *Store, known map[string]bool) error {
	own := filepath.Join(string(e.Dir), "profiles", st.Name, "code", "projects")
	for _, c := range st.Cards {
		if c.CLI == "" || known[c.CLI] || strings.ContainsAny(c.CLI, `\/*?[`) {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(globEscape(own), "*", c.CLI+".jsonl"))
		for _, f := range files {
			from := filepath.Dir(f)
			to := filepath.Join(e.ClaudeHome, "projects", filepath.Base(from))
			if err := os.MkdirAll(to, 0o700); err != nil {
				return err
			}
			for _, name := range []string{c.CLI + ".jsonl", c.CLI} {
				if fsx.Exists(filepath.Join(from, name)) && !fsx.Exists(filepath.Join(to, name)) {
					if err := os.Rename(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
						return err
					}
				}
			}
			known[c.CLI] = true
		}
	}
	return nil
}

type memo struct {
	Sessions []string `json:"sessions"`
	Envs     []string `json:"envs"`
}

func set(list []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range list {
		m[s] = true
	}
	return m
}

// ToProfile brings the chosen projects into a closed profile.
func (e *Engine) ToProfile(id string) (Result, error) {
	s, err := e.load(id)
	if err != nil {
		return Result{}, err
	}
	defer s.unlock()
	i := slices.IndexFunc(s.profiles, func(p profile.Profile) bool { return p.ID == id })
	if i < 0 {
		return Result{}, profile.ErrUnknown
	}
	p, target := s.profiles[i], s.stores[id]
	if !p.Shared {
		return Result{Reason: NoProject}, nil
	}
	if open, err := e.IsOpen(id); err != nil || open {
		return Result{Reason: Open}, err
	}
	if target.OrgDir == "" {
		return Result{Reason: SignedOut}, nil
	}
	known := e.transcripts()
	if err := e.adopt(target, known); err != nil {
		return Result{}, err
	}
	base := filepath.Join(string(e.Dir), "profiles", id)
	var m memo
	if b, err := fsx.Read(filepath.Join(base, "synchro.json")); err == nil {
		if err := json.Unmarshal(b, &m); err != nil {
			return Result{}, err
		}
	}
	chosen := set(p.Projects)
	actions := plan(request{
		sources: append([]*Store{s.main}, s.others(id)...), target: target, account: target.Current,
		accept:        func(i item) bool { return chosen[i.key] && !s.hive.blocked(target.Current, i.key) },
		hasTranscript: func(c Card) bool { return known[c.CLI] },
		receivedCards: set(m.Sessions), receivedEnvs: set(m.Envs),
	})
	if len(actions) == 0 {
		return Result{}, nil
	}
	// Remembered before writing: a crash must not leave a received record unknown.
	for _, a := range actions {
		if a.kind == add && !slices.Contains(m.Sessions, a.id) {
			m.Sessions = append(m.Sessions, a.id)
		}
		if a.kind == addEnv && !slices.Contains(m.Envs, a.id) {
			m.Envs = append(m.Envs, a.id)
		}
	}
	b, err := encode(m)
	if err != nil {
		return Result{}, err
	}
	if err := fsx.WriteAtomic(filepath.Join(base, "synchro.json"), b); err != nil {
		return Result{}, err
	}
	if err := apply(target, map[string][]action{target.Current: actions}, filepath.Join(base, "sauvegardes"), 3, nil); err != nil {
		return Result{}, err
	}
	var r Result
	r.count(actions)
	return r, nil
}

func (e *Engine) mainBackups() string {
	if e.HivePath != "" && fsx.Exists(e.HivePath) {
		return filepath.Join(filepath.Dir(e.HivePath), "sauvegardes")
	}
	return filepath.Join(string(e.Dir), "sauvegardes")
}

// ToMain brings the work done in the profiles back into the usual Claude, which must be closed.
func (e *Engine) ToMain() (Result, error) {
	s, err := e.load("")
	if err != nil {
		return Result{}, err
	}
	defer s.unlock()
	if open, err := e.IsMainOpen(); err != nil {
		return Result{}, err
	} else if open {
		return Result{}, ErrMainOpen
	}
	chosen := map[string]map[string]bool{}
	for _, p := range s.profiles {
		chosen[p.ID] = set(p.Projects)
	}
	known := e.transcripts()
	var r Result
	plans := map[string][]action{}
	for account := range s.main.Accounts {
		has := map[string]bool{}
		for _, c := range s.main.Cards {
			has[c.Key] = has[c.Key] || c.Account == account
		}
		for _, p := range s.main.Presets() {
			has[p.Key] = has[p.Key] || p.Account == account
		}
		actions := plan(request{
			sources: s.others(usual), target: s.main, account: account,
			// To an account that already has the project, to the same account, or by a rule of the Ruche.
			accept: func(i item) bool {
				return chosen[i.store][i.key] && !s.hive.blocked(account, i.key) &&
					(has[i.key] || i.account == account || s.hive.rule(i.account, account, i.key) == "partage")
			},
			hasTranscript: func(c Card) bool { return known[c.CLI] },
		})
		for _, a := range actions {
			if a.kind == add && a.card.Account != account {
				s.hive.received("session:"+a.id, a.card.Account, account)
			}
			if a.kind == addEnv && a.preset.Account != account {
				s.hive.received("preset:"+a.id, a.preset.Account, account)
			}
		}
		plans[account] = actions
		r.count(actions)
	}
	var change *stateChange
	if s.hive.found {
		b, err := encode(s.hive.all)
		if err != nil {
			return Result{}, err
		}
		change = &stateChange{e.HivePath, b}
	}
	if err := apply(s.main, plans, e.mainBackups(), 10, change); err != nil {
		return Result{}, err
	}
	return r, nil
}

// UndoMain cancels the last ToMain.
func (e *Engine) UndoMain() error {
	unlock, err := fsx.Lock(filepath.Join(string(e.Dir), "sync.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	if open, err := e.IsMainOpen(); err != nil {
		return err
	} else if open {
		return ErrMainOpen
	}
	return undoLast(e.mainBackups())
}

// globEscape protects a folder name that contains glob characters.
func globEscape(path string) string {
	if os.PathSeparator == '\\' { // no escape character on Windows
		return strings.ReplaceAll(path, "[", "[[]")
	}
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(path)
}
