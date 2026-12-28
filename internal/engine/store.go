// Package engine shares projects between the usual Claude and the profiles.
// It writes light session records only; a conversation is never copied.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
)

var (
	uuid     = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	worktree = regexp.MustCompile(`(?i)[\\/]\.claude[\\/]worktrees[\\/].*$`)
	scratch  = regexp.MustCompile(`(?i)[\\/]Claude[\\/]scratch-workspaces([\\/]|$)`)

	// ErrFormat means Claude changed a file format: nothing is written.
	ErrFormat = errors.New("unknown environments format")
)

// Card is what we need to know about a session record.
type Card struct {
	ID, Key, Root string
	Last          int64
	Archived      bool
	CLI, File     string
	Account       string
	Store         string
}

// Preset is a saved environment.
type Preset struct {
	ID, Name, Key, Root string
	Account, Store      string
	Raw                 json.RawMessage
}

type object = map[string]json.RawMessage

// Store is the data folder of one Claude.
type Store struct {
	Name, AppData   string
	Current, OrgDir string // connected account, and its folder made by Claude itself
	Cards           []Card
	Accounts        map[string]string // account -> folder of its sessions
	tombs           map[string]bool   // account|session deleted by the user
	presets         object            // nil when the file does not exist
}

func (s *Store) presetsPath() string { return filepath.Join(s.AppData, "ccd-session-presets.json") }

// projectRoot attaches a worktree to its project.
func projectRoot(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		path = strings.ReplaceAll(path, "/", `\`)
	}
	return strings.TrimRight(worktree.ReplaceAllString(path, ""), `\/`)
}

func shareable(root string) bool { return root != "" && !scratch.MatchString(root) }

// Key identifies a project: its folder, whatever the case where the disk ignores it.
func Key(root string) string {
	if runtime.GOOS == "linux" {
		return root
	}
	return strings.ToLower(root)
}

func text(o object, name string) string {
	var s string
	_ = json.Unmarshal(o[name], &s)
	return s
}

func readObject(path string) (object, error) {
	b, err := fsx.Read(path)
	if err != nil {
		return nil, err
	}
	var o object
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return o, nil
}

// readCard returns false for a damaged record or one that is not a shareable project.
func readCard(path string) (Card, bool) {
	b, err := fsx.Read(path)
	if err != nil {
		return Card{}, false
	}
	var r struct {
		SessionID, CliSessionID, Cwd, OriginCwd string
		LastActivityAt                          float64
		IsArchived                              bool
	}
	if json.Unmarshal(b, &r) != nil || r.SessionID == "" || filepath.Base(path) != r.SessionID+".json" {
		return Card{}, false
	}
	if r.OriginCwd == "" {
		r.OriginCwd = r.Cwd
	}
	root := projectRoot(r.OriginCwd)
	return Card{ID: r.SessionID, Key: Key(root), Root: root, Last: int64(r.LastActivityAt), Archived: r.IsArchived, CLI: r.CliSessionID, File: path}, shareable(root)
}

func subdirs(path string) []string {
	var names []string
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		if e.IsDir() && uuid.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// ReadStore reads one Claude, open or not. It never writes.
func ReadStore(appData, name string) (*Store, error) {
	s := &Store{Name: name, AppData: appData, Accounts: map[string]string{}, tombs: map[string]bool{}}
	org := ""
	config, err := readObject(filepath.Join(appData, "config.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	s.Current, org = text(config, "lastKnownAccountUuid"), text(config, "lastActiveOrgUuid")

	root := filepath.Join(appData, "claude-code-sessions")
	for _, account := range subdirs(root) {
		most := -1
		for _, o := range subdirs(filepath.Join(root, account)) {
			dir := filepath.Join(root, account, o)
			var index struct{ Archived []string }
			if b, err := fsx.Read(filepath.Join(dir, "archived-sessions.idx")); err == nil {
				_ = json.Unmarshal(b, &index)
			}
			archived := map[string]bool{}
			for _, id := range index.Archived {
				archived[id] = true
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			n := 0
			for _, e := range entries {
				if id, ok := strings.CutPrefix(e.Name(), "deleted_"); ok {
					s.tombs[account+"|local_"+id] = true
					continue
				}
				if !strings.HasPrefix(e.Name(), "local_") || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				n++
				if c, ok := readCard(filepath.Join(dir, e.Name())); ok {
					c.Archived = c.Archived || archived[c.ID]
					c.Account, c.Store = account, name
					s.Cards = append(s.Cards, c)
				}
			}
			if n > most {
				most, s.Accounts[account] = n, dir
			}
		}
	}
	if uuid.MatchString(s.Current) {
		dir := filepath.Join(root, s.Current, org)
		if uuid.MatchString(org) && fsx.Exists(dir) {
			s.Accounts[s.Current] = dir
		}
		s.OrgDir = s.Accounts[s.Current]
	}

	s.presets, err = readObject(s.presetsPath())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	var by object
	if err != nil || json.Unmarshal(s.presets["byAccount"], &by) != nil || by == nil {
		return nil, ErrFormat
	}
	return s, nil
}

// Presets lists the local environments of every account.
func (s *Store) Presets() []Preset {
	var by map[string]json.RawMessage
	_ = json.Unmarshal(s.presets["byAccount"], &by)
	accounts := make([]string, 0, len(by))
	for a := range by {
		accounts = append(accounts, a)
	}
	sort.Strings(accounts)
	var list []Preset
	for _, a := range accounts {
		var entry struct{ Presets []json.RawMessage }
		_ = json.Unmarshal(by[a], &entry)
		for _, raw := range entry.Presets {
			var p struct {
				ID, Name string
				Target   struct{ Kind, Cwd string }
			}
			if json.Unmarshal(raw, &p) != nil || p.ID == "" || p.Target.Kind != "local" {
				continue
			}
			if root := projectRoot(p.Target.Cwd); shareable(root) {
				list = append(list, Preset{ID: p.ID, Name: p.Name, Key: Key(root), Root: root, Account: a, Store: s.Name, Raw: raw})
			}
		}
	}
	return list
}
