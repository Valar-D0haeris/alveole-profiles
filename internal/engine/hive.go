package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
)

// hive reads the optional state of the Ruche tool, which shares projects between the
// accounts of one Claude. When it is there, its isolation rules always win.
type hive struct {
	path  string
	found bool
	all   map[string]any
}

func readHive(path string) (*hive, error) {
	h := &hive{path: path, all: map[string]any{}}
	b, err := fsx.Read(path)
	if errors.Is(err, os.ErrNotExist) || path == "" {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	// An unreadable state must stop the sync: isolation could no longer be honoured.
	if err := d.Decode(&h.all); err != nil {
		return nil, err
	}
	h.found = true
	return h, nil
}

func (h *hive) section(name string) map[string]any {
	m, ok := h.all[name].(map[string]any)
	if !ok {
		m = map[string]any{}
		h.all[name] = m
	}
	return m
}

func (h *hive) rule(from, to, key string) string {
	pair, _ := h.section("regles")[from+">"+to].(map[string]any)
	s, _ := pair[key].(string)
	return s
}

// blocked: one refusal towards this account is enough.
func (h *hive) blocked(account, key string) bool {
	for pair := range h.section("regles") {
		if from, to, ok := strings.Cut(pair, ">"); ok && to == account && h.rule(from, to, key) == "bloque" {
			return true
		}
	}
	return false
}

func (h *hive) projectName(key string) string {
	p, _ := h.section("projets")[key].(map[string]any)
	s, _ := p["nom"].(string)
	return s
}

// received records where an item comes from, so the Ruche keeps applying its rules to it.
func (h *hive) received(item, from, to string) {
	owners := h.section("proprietaires")
	if _, ok := owners[item]; !ok {
		owners[item] = from
	}
	set := map[string]bool{item: true}
	list, _ := h.section("importes")[to].([]any)
	for _, v := range list {
		if s, ok := v.(string); ok {
			set[s] = true
		}
	}
	names := make([]string, 0, len(set))
	for s := range set {
		names = append(names, s)
	}
	sort.Strings(names)
	stored := make([]any, len(names))
	for i, s := range names {
		stored[i] = s
	}
	h.section("importes")[to] = stored
}
