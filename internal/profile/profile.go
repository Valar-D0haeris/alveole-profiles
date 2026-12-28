// Package profile stores the list of profiles. The file format is the one of the
// PowerShell application that came first, so its profiles can be used as they are.
package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"golang.org/x/text/unicode/norm"
)

// Profile is one separate Claude.
type Profile struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	IconType  string   `json:"iconType"`
	IconPath  string   `json:"iconPath"`
	IconFile  string   `json:"iconSource"`
	Email     string   `json:"email"`
	Note      string   `json:"note"`
	Created   string   `json:"createdAt"`
	Launched  string   `json:"lastLaunch"`
	WorkDir   string   `json:"workDir"`
	Desktop   bool     `json:"desktopShortcut"`
	StartMenu bool     `json:"startMenuShortcut"`
	Shortcuts []string `json:"shortcuts"`
	// Projects holds the keys of the projects to show in this profile.
	Projects []string `json:"projects"`
	// Shared: conversations live in the common ~/.claude. Never goes back to false,
	// which would hide the conversations of the profile.
	Shared bool `json:"sharedConfig"`
}

type file struct {
	Version  int       `json:"version"`
	Profiles []Profile `json:"profiles"`
}

var (
	// ErrUnknown means the profile was deleted or never existed.
	ErrUnknown = errors.New("unknown profile")
	validID    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Dir is the folder that holds profiles.json and the data of each profile.
type Dir string

func (d Dir) file() string { return filepath.Join(string(d), "profiles.json") }

// Path returns the data folder of a profile, or an error for an id that could point elsewhere.
func (d Dir) Path(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", ErrUnknown
	}
	return filepath.Join(string(d), "profiles", id), nil
}

func parse(b []byte) ([]Profile, error) {
	var raw struct {
		Profiles []json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	list := []Profile{}
	for _, r := range raw.Profiles {
		p := Profile{Color: "#4F6BED", IconType: "initials", Desktop: true, StartMenu: true}
		if err := json.Unmarshal(r, &p); err != nil {
			return nil, err
		}
		if validID.MatchString(p.ID) {
			list = append(list, p)
		}
	}
	return list, nil
}

// List reads the profiles, from the backup copy if the main file is damaged.
func (d Dir) List() ([]Profile, error) {
	b, err := fsx.Read(d.file())
	if errors.Is(err, os.ErrNotExist) {
		return []Profile{}, nil
	}
	if err == nil {
		var list []Profile
		if list, err = parse(b); err == nil {
			return list, nil
		}
	}
	if b, berr := fsx.Read(d.file() + ".bak"); berr == nil {
		if list, berr := parse(b); berr == nil {
			return list, nil
		}
	}
	return nil, err
}

// Get returns one profile.
func (d Dir) Get(id string) (Profile, error) {
	list, err := d.List()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return Profile{}, ErrUnknown
}

// Update changes the list under a lock, so two windows never lose each other's work.
func (d Dir) Update(change func([]Profile) ([]Profile, error)) error {
	if err := os.MkdirAll(filepath.Join(string(d), "profiles"), 0o700); err != nil {
		return err
	}
	unlock, err := fsx.Lock(filepath.Join(string(d), "profiles.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	list, err := d.List()
	if err != nil {
		return err
	}
	if list, err = change(list); err != nil {
		return err
	}
	b, err := json.MarshalIndent(file{Version: 1, Profiles: list}, "", "  ")
	if err != nil {
		return err
	}
	if old, err := fsx.Read(d.file()); err == nil && json.Valid(old) {
		if err := fsx.WriteAtomic(d.file()+".bak", old); err != nil {
			return err
		}
	}
	return fsx.WriteAtomic(d.file(), b)
}

// Edit changes one profile.
func (d Dir) Edit(id string, change func(*Profile)) error {
	return d.Update(func(list []Profile) ([]Profile, error) {
		for i := range list {
			if list[i].ID == id {
				change(&list[i])
				return list, nil
			}
		}
		return nil, ErrUnknown
	})
}

// NewID makes a folder-safe id that is not taken, even by the data of a deleted profile.
func (d Dir) NewID(name string, list []Profile) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case !unicode.Is(unicode.Mn, r) && b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	base := b.String()
	if len(base) > 40 {
		base = base[:40]
	}
	if base = strings.Trim(base, "-"); base == "" {
		base = "profile"
	}
	taken := func(id string) bool {
		for _, p := range list {
			if p.ID == id {
				return true
			}
		}
		return fsx.Exists(filepath.Join(string(d), "profiles", id))
	}
	id := base
	for i := 2; taken(id); i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	return id
}
