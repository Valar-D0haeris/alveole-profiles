package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
)

const minFree = 200 << 20

var (
	// ErrDisk means there is too little space left to write safely.
	ErrDisk = errors.New("not enough disk space")
	// ErrNoBackup means there is nothing to undo.
	ErrNoBackup = errors.New("no backup")

	// Fields that belong to the account a session comes from: its connectors and online copies.
	accountFields = []string{
		"remoteMcpServersConfig", "enabledMcpTools", "connectorKeyHolders", "connectorWireNames", "withheldConnectorHosts",
		"cliMcpAppServerNames", "mcpConnectorsAsked", "mcpToolsAskedOff", "outboundCCRRemoteId", "localFormSessionId",
	}
	freeSpace = fsx.Free
)

type savedFile struct {
	Target string `json:"cible"`
	Copy   string `json:"copie"`
}

// manifest keeps the French names of the Ruche tool, which can undo these backups too.
type manifest struct {
	Created  []string    `json:"creees"`
	Replaced []savedFile `json:"remplacees"`
	Removed  []savedFile `json:"retirees"`
	Envs     *savedFile  `json:"envs"`
	State    *savedFile  `json:"etat"`
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSpace(b.Bytes()), err
}

// lightCard drops the fields of the source account and keeps those of the destination.
func lightCard(source, existing string) ([]byte, error) {
	card, err := readObject(source)
	if err != nil {
		return nil, err
	}
	old := object{}
	if existing != "" {
		if old, err = readObject(existing); err != nil {
			return nil, err
		}
	}
	for _, f := range accountFields {
		delete(card, f)
		if v, ok := old[f]; ok {
			card[f] = v
		}
	}
	return encode(card)
}

type writer struct {
	dir string
	m   manifest
	n   int
}

func newWriter(root string) (*writer, error) {
	base := filepath.Join(root, time.Now().Format("20060102-150405"))
	dir := base
	for i := 2; fsx.Exists(dir); i++ {
		dir = base + "-" + strconv.Itoa(i)
	}
	w := &writer{dir: dir, m: manifest{Created: []string{}, Replaced: []savedFile{}, Removed: []savedFile{}}}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return w, w.log()
}

func (w *writer) log() error {
	b, err := json.MarshalIndent(w.m, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(filepath.Join(w.dir, "manifeste.json"), b)
}

func (w *writer) save(path string) (savedFile, error) {
	w.n++
	s := savedFile{path, filepath.Join(w.dir, strconv.Itoa(w.n)+"-"+filepath.Base(path))}
	return s, fsx.Copy(path, s.Copy)
}

// The manifest is up to date before each write, so an interrupted sync can still be undone.
func (w *writer) card(t *Store, account string, a action) error {
	if a.kind == add {
		path := t.cardPath(account, a.id)
		b, err := lightCard(a.card.File, "")
		if err != nil {
			return err
		}
		w.m.Created = append(w.m.Created, path)
		if err := w.log(); err != nil {
			return err
		}
		return fsx.WriteAtomic(path, b)
	}
	saved, err := w.save(a.target)
	if err != nil {
		return err
	}
	if a.kind == remove {
		w.m.Removed = append(w.m.Removed, saved)
		if err := w.log(); err != nil {
			return err
		}
		return os.Remove(a.target)
	}
	b, err := lightCard(a.card.File, a.target)
	if err != nil {
		return err
	}
	w.m.Replaced = append(w.m.Replaced, saved)
	if err := w.log(); err != nil {
		return err
	}
	return fsx.WriteAtomic(a.target, b)
}

func (w *writer) presets(t *Store, plans map[string][]action, accounts []string) error {
	doc, by := object{}, map[string]object{}
	for k, v := range t.presets {
		doc[k] = v
	}
	if t.presets != nil {
		if err := json.Unmarshal(doc["byAccount"], &by); err != nil {
			return ErrFormat
		}
	}
	changed := false
	for _, account := range accounts {
		entry := by[account]
		if entry == nil {
			entry = object{}
		}
		var list []json.RawMessage
		if raw, ok := entry["presets"]; ok && json.Unmarshal(raw, &list) != nil {
			return ErrFormat
		}
		touched := false
		for _, a := range plans[account] {
			switch a.kind {
			case addEnv:
				list, touched = append(list, a.preset.Raw), true
			case removeEnv:
				kept := []json.RawMessage{}
				for _, raw := range list {
					var p struct{ ID string }
					if _ = json.Unmarshal(raw, &p); p.ID != a.id {
						kept = append(kept, raw)
					}
				}
				list, touched = kept, true
			}
		}
		if !touched {
			continue
		}
		b, err := encode(list)
		if err != nil {
			return err
		}
		entry["presets"], by[account], changed = b, entry, true
	}
	if !changed {
		return nil
	}
	b, err := encode(by)
	if err != nil {
		return err
	}
	doc["byAccount"] = b
	if b, err = encode(doc); err != nil {
		return err
	}
	if t.presets != nil {
		saved, err := w.save(t.presetsPath())
		if err != nil {
			return err
		}
		w.m.Envs = &saved
	} else {
		w.m.Created = append(w.m.Created, t.presetsPath())
	}
	if err := w.log(); err != nil {
		return err
	}
	return fsx.WriteAtomic(t.presetsPath(), b)
}

type stateChange struct {
	path string
	data []byte
}

// apply writes the plans of every account under one backup, hence one undo.
func apply(t *Store, plans map[string][]action, backups string, keep int, state *stateChange) error {
	var accounts []string
	for a, p := range plans {
		if len(p) == 0 {
			continue
		}
		if t.Accounts[a] == "" {
			return ErrFormat
		}
		accounts = append(accounts, a)
	}
	if len(accounts) == 0 {
		return nil
	}
	sort.Strings(accounts)
	if free, err := freeSpace(t.AppData); err != nil {
		return err
	} else if free < minFree {
		return ErrDisk
	}
	w, err := newWriter(backups)
	if err != nil {
		return err
	}
	if state != nil {
		saved, err := w.save(state.path)
		if err != nil {
			return err
		}
		w.m.State = &saved
		if err := w.log(); err != nil {
			return err
		}
		if err := fsx.WriteAtomic(state.path, state.data); err != nil {
			return err
		}
	}
	for _, account := range accounts {
		for _, a := range plans[account] {
			if a.kind == addEnv || a.kind == removeEnv {
				continue
			}
			if err := w.card(t, account, a); err != nil {
				return err
			}
		}
	}
	if err := w.presets(t, plans, accounts); err != nil {
		return err
	}
	return prune(backups, keep)
}

// prune deletes our oldest backups. Folders without a manifest are not ours.
func prune(root string, keep int) error {
	entries, err := os.ReadDir(root) // sorted by name, so by date
	if err != nil {
		return err
	}
	var ours []string
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if e.IsDir() && (fsx.Exists(filepath.Join(dir, "manifeste.json")) || fsx.Exists(filepath.Join(dir, "manifeste.restaure.json"))) {
			ours = append(ours, dir)
		}
	}
	for len(ours) > keep {
		if err := os.RemoveAll(ours[0]); err != nil {
			return err
		}
		ours = ours[1:]
	}
	return nil
}

// undoLast puts back everything the last sync changed. What it replaces is kept beside the backup.
func undoLast(root string) error {
	entries, _ := os.ReadDir(root)
	for i := len(entries) - 1; i >= 0; i-- {
		dir := filepath.Join(root, entries[i].Name())
		path := filepath.Join(dir, "manifeste.json")
		b, err := fsx.Read(path)
		if err != nil {
			continue
		}
		var m manifest
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		aside := filepath.Join(dir, "avant-restauration")
		if err := os.MkdirAll(aside, 0o700); err != nil {
			return err
		}
		n := 0
		keep := func(p string) error {
			n++
			err := fsx.Copy(p, filepath.Join(aside, strconv.Itoa(n)+"-"+filepath.Base(p)))
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		for _, p := range m.Created {
			if err := keep(p); err != nil {
				return err
			}
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		back := append(m.Replaced, m.Removed...)
		for _, s := range []*savedFile{m.Envs, m.State} {
			if s != nil {
				back = append(back, *s)
			}
		}
		for _, s := range back {
			if err := keep(s.Target); err != nil {
				return err
			}
			if err := fsx.Copy(s.Copy, s.Target); err != nil {
				return err
			}
		}
		return os.Rename(path, filepath.Join(dir, "manifeste.restaure.json"))
	}
	return ErrNoBackup
}
