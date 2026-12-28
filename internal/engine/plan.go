package engine

import (
	"path/filepath"
	"sort"
)

type kind int

const (
	add kind = iota
	update
	remove
	addEnv
	removeEnv
)

type action struct {
	kind   kind
	id     string
	card   Card
	preset Preset
	target string // existing record in the destination
}

type item struct{ key, account, store string }

func (c Card) item() item   { return item{c.Key, c.Account, c.Store} }
func (p Preset) item() item { return item{p.Key, p.Account, p.Store} }

type request struct {
	sources       []*Store
	target        *Store
	account       string
	accept        func(item) bool
	hasTranscript func(Card) bool
	// Sessions and environments received earlier; dropped when accept no longer wants them.
	receivedCards, receivedEnvs map[string]bool
}

// plan compares and decides. It touches nothing.
func plan(r request) []action {
	mine, best := map[string]Card{}, map[string]Card{}
	for _, c := range r.target.Cards {
		if c.Account == r.account {
			mine[c.ID] = c
		}
	}
	for _, s := range r.sources {
		for _, c := range s.Cards {
			if s.Name == r.target.Name && c.Account == r.account {
				continue
			}
			if b, ok := best[c.ID]; !ok || c.Last > b.Last {
				best[c.ID] = c
			}
		}
	}
	var actions []action
	for id, c := range best {
		if !r.accept(c.item()) {
			continue
		}
		if m, ok := mine[id]; ok {
			if c.Last > m.Last {
				actions = append(actions, action{kind: update, id: id, card: c, target: m.File})
			}
		} else if !c.Archived && !r.target.tombs[r.account+"|"+id] && r.hasTranscript(c) {
			actions = append(actions, action{kind: add, id: id, card: c})
		}
	}
	for id := range r.receivedCards {
		m, here := mine[id]
		b, elsewhere := best[id]
		// Removed only if another Claude has a version at least as recent.
		if here && elsewhere && b.Last >= m.Last && !r.accept(m.item()) {
			actions = append(actions, action{kind: remove, id: id, card: m, target: m.File})
		}
	}
	sort.Slice(actions, func(i, j int) bool { return actions[i].id < actions[j].id })

	seen := map[string]bool{}
	mark := func(p Preset) { seen["id:"+p.ID], seen[p.Name+"|"+p.Key] = true, true }
	for _, p := range r.target.Presets() {
		if p.Account != r.account {
			continue
		}
		mark(p)
		if r.receivedEnvs[p.ID] && !r.accept(p.item()) {
			actions = append(actions, action{kind: removeEnv, id: p.ID, preset: p})
		}
	}
	for _, s := range r.sources {
		for _, p := range s.Presets() {
			if !seen["id:"+p.ID] && !seen[p.Name+"|"+p.Key] && r.accept(p.item()) {
				mark(p)
				actions = append(actions, action{kind: addEnv, id: p.ID, preset: p})
			}
		}
	}
	return actions
}

func (s *Store) cardPath(account, id string) string {
	return filepath.Join(s.Accounts[account], id+".json")
}
