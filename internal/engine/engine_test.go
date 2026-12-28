package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"github.com/Valar-D0haeris/alveole/internal/profile"
)

const (
	A = "aaaaaaaa-0000-4000-8000-000000000001"
	B = "bbbbbbbb-0000-4000-8000-000000000002"
	C = "cccccccc-0000-4000-8000-000000000003"
)

type fields = map[string]any

// world is a fake computer: a usual Claude on account A, a profile "one" on account B.
type world struct {
	*testing.T
	e                  *Engine
	root, main, one    string
	alpha, beta        string
	openIDs            map[string]bool
	mainOpen, noScript bool
}

func newWorld(t *testing.T) *world {
	root := t.TempDir()
	w := &world{T: t, root: root, main: filepath.Join(root, "main"), openIDs: map[string]bool{}}
	w.e = &Engine{
		Dir: profile.Dir(filepath.Join(root, "alv [x]")), MainAppData: w.main, ClaudeHome: filepath.Join(root, ".claude"),
		HivePath:   filepath.Join(root, "ruche", "etat.json"),
		IsOpen:     func(id string) (bool, error) { return w.openIDs[id], nil },
		IsMainOpen: func() (bool, error) { return w.mainOpen, nil },
	}
	w.one = w.e.desktop("one")
	w.alpha, w.beta = filepath.Join(root, "Work", "Alpha"), filepath.Join(root, "Work", "Beta")
	for _, d := range []string{w.alpha, w.beta} {
		w.must(os.MkdirAll(d, 0o700))
	}
	w.login(w.main, A)
	w.login(w.one, B)
	w.card(w.main, A, "a1", w.alpha, 100, nil)
	w.card(w.main, A, "a2", filepath.Join(w.alpha, ".claude", "worktrees", "x"), 200, nil)
	w.card(w.main, A, "b1", w.beta, 100, nil)
	w.envs(w.main, map[string][][3]string{A: {{"e1", "Alpha", w.alpha}, {"e2", "Beta", w.beta}}})
	w.profiles(profile.Profile{ID: "one", Shared: true, Projects: []string{Key(w.alpha)}})
	return w
}

func (w *world) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *world) put(path string, v any) {
	w.Helper()
	b, ok := v.(string)
	if !ok {
		j, err := json.Marshal(v)
		w.must(err)
		b = string(j)
	}
	w.must(os.MkdirAll(filepath.Dir(path), 0o700))
	w.must(os.WriteFile(path, []byte(b), 0o600))
}

func org(account string) string { return account[:8] + "-1111-4000-8000-000000000009" }

func (w *world) login(data, account string) {
	w.put(filepath.Join(data, "config.json"), fields{"lastKnownAccountUuid": account, "lastActiveOrgUuid": org(account)})
	w.must(os.MkdirAll(filepath.Join(data, "claude-code-sessions", account, org(account)), 0o700))
}

func path(data, account, id string) string {
	return filepath.Join(data, "claude-code-sessions", account, org(account), "local_"+id+".json")
}

func (w *world) card(data, account, id, cwd string, last int64, extra fields) {
	c := fields{
		"sessionId": "local_" + id, "cliSessionId": "cli-" + id, "cwd": cwd, "originCwd": cwd, "lastActivityAt": last,
		"title": "Été <" + id + "> & co", "isArchived": false,
		"unknown":                fields{"date": "2026-01-02T03:04:05.678Z", "big": json.Number("1234567890123456789")},
		"remoteMcpServersConfig": []any{fields{"uuid": "connector-" + account, "fat": strings.Repeat("x", 50000)}},
		"enabledMcpTools":        fields{account: true},
	}
	for k, v := range extra {
		c[k] = v
	}
	w.put(path(data, account, id), c)
	if !w.noScript {
		w.put(filepath.Join(w.e.ClaudeHome, "projects", "p", "cli-"+id+".jsonl"), "{}")
	}
}

func (w *world) envs(data string, accounts map[string][][3]string) {
	by := fields{}
	for a, list := range accounts {
		presets := []any{}
		for _, p := range list {
			presets = append(presets, fields{"id": p[0], "name": p[1], "target": fields{"kind": "local", "cwd": p[2]}})
		}
		by[a] = fields{"presets": presets, "builtIns": fields{"keep": 1}}
	}
	w.put(filepath.Join(data, "ccd-session-presets.json"), fields{"byAccount": by, "other": true})
}

func (w *world) profiles(list ...profile.Profile) {
	w.must(w.e.Dir.Update(func([]profile.Profile) ([]profile.Profile, error) { return list, nil }))
}

func (w *world) hive(v fields) { w.put(w.e.HivePath, v) }

func (w *world) toOne() Result {
	w.Helper()
	r, err := w.e.ToProfile("one")
	w.must(err)
	return r
}

func (w *world) toMain() Result {
	w.Helper()
	r, err := w.e.ToMain()
	w.must(err)
	return r
}

func (w *world) want(got, want Result) {
	w.Helper()
	if got != want {
		w.Fatalf("got %+v, want %+v", got, want)
	}
}

func (w *world) exists(p string, want bool) {
	w.Helper()
	if fsx.Exists(p) != want {
		w.Fatalf("exists(%s) should be %v", p, want)
	}
}

func (w *world) read(p string) fields {
	w.Helper()
	b, err := os.ReadFile(p)
	w.must(err)
	var f fields
	w.must(json.Unmarshal(b, &f))
	return f
}

func (w *world) snapshot(dirs ...string) map[string]string {
	files := map[string]string{}
	for _, d := range dirs {
		w.must(filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || strings.HasSuffix(p, ".lock") {
				return err
			}
			b, err := os.ReadFile(p)
			files[p] = string(b)
			return err
		}))
	}
	return files
}

func (w *world) same(a, b map[string]string) {
	w.Helper()
	if !reflect.DeepEqual(a, b) {
		w.Fatal("files changed")
	}
}

func TestBringsOnlyChosenProjectsAsLightCards(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot(w.main, w.e.ClaudeHome)
	w.want(w.toOne(), Result{Added: 2, Environments: 1})
	w.exists(path(w.one, B, "a2"), true) // a worktree belongs to its project
	w.exists(path(w.one, B, "b1"), false)
	b, err := os.ReadFile(path(w.one, B, "a1"))
	w.must(err)
	if len(b) > 2000 || strings.Contains(string(b), "connector") {
		t.Error("account data was copied")
	}
	for _, s := range []string{"2026-01-02T03:04:05.678Z", "1234567890123456789"} {
		if !strings.Contains(string(b), s) {
			t.Errorf("%s was altered", s)
		}
	}
	if w.read(path(w.one, B, "a1"))["title"] != "Été <a1> & co" {
		t.Error("the title was altered")
	}
	w.same(before, w.snapshot(w.main, w.e.ClaudeHome))
	for p := range w.snapshot(string(w.e.Dir)) {
		if strings.HasSuffix(p, ".jsonl") {
			t.Error("a conversation was copied")
		}
	}
	state := w.snapshot(string(w.e.Dir))
	w.want(w.toOne(), Result{})
	w.same(state, w.snapshot(string(w.e.Dir)))
}

func TestNewestVersionWins(t *testing.T) {
	w := newWorld(t)
	w.toOne()
	w.card(w.main, A, "a1", w.alpha, 500, fields{"title": "new"})
	w.card(w.one, B, "a1", w.alpha, 300, nil)
	w.card(w.one, B, "a2", w.alpha, 900, fields{"title": "mine"})
	w.want(w.toOne(), Result{Updated: 1})
	c := w.read(path(w.one, B, "a1"))
	if c["title"] != "new" || c["remoteMcpServersConfig"].([]any)[0].(fields)["uuid"] != "connector-"+B {
		t.Fatalf("wrong merge: %v", c["title"])
	}
	if w.read(path(w.one, B, "a2"))["title"] != "mine" {
		t.Fatal("a newer session was overwritten")
	}
}

func TestSessionsLeftAlone(t *testing.T) {
	w := newWorld(t)
	w.put(filepath.Join(filepath.Dir(path(w.one, B, "x")), "deleted_a1"), "") // deleted in the profile
	w.card(w.main, A, "a3", w.alpha, 1, fields{"isArchived": true})
	w.card(w.main, A, "a5", w.alpha, 1, nil)
	w.put(filepath.Join(filepath.Dir(path(w.main, A, "x")), "archived-sessions.idx"), fields{"v": 1, "archived": []string{"local_a5"}})
	w.put(path(w.main, A, "a9"), `{"sessionId":`)
	w.noScript = true
	w.card(w.main, A, "a4", w.alpha, 1, nil)
	w.want(w.toOne(), Result{Added: 1, Environments: 1})
	w.exists(path(w.one, B, "a2"), true)
}

func TestIsolationRulesWin(t *testing.T) {
	w := newWorld(t)
	w.hive(fields{"regles": fields{C + ">" + B: fields{Key(w.alpha): "bloque"}}, "projets": fields{Key(w.beta): fields{"nom": "Nice"}}})
	w.want(w.toOne(), Result{})
	list, err := w.e.Projects("one")
	w.must(err)
	if len(list) != 2 || !list[0].Isolated || list[0].Sessions != 2 || list[1].Name != "Nice" || list[1].Isolated {
		t.Fatalf("%+v", list)
	}
	w.put(w.e.HivePath, "{")
	if _, err := w.e.ToProfile("one"); err == nil {
		t.Fatal("an unreadable rule file must stop the sync")
	}
}

func TestUncheckedProjectLeaves(t *testing.T) {
	w := newWorld(t)
	w.toOne()
	w.card(w.one, B, "a2", w.alpha, 999, nil)
	w.card(w.one, B, "own", w.alpha, 5, nil)
	w.profiles(profile.Profile{ID: "one", Shared: true})
	w.want(w.toOne(), Result{Removed: 1, Environments: 1})
	w.exists(path(w.one, B, "a1"), false)
	w.exists(path(w.one, B, "a2"), true)
	w.exists(path(w.one, B, "own"), true)
	w.exists(path(w.main, A, "a1"), true)
}

func TestProfileNotReady(t *testing.T) {
	w := newWorld(t)
	w.openIDs["one"] = true
	before := w.snapshot(w.one)
	w.want(w.toOne(), Result{Reason: Open})
	w.same(before, w.snapshot(w.one))
	w.openIDs["one"] = false
	w.must(os.RemoveAll(w.one))
	w.want(w.toOne(), Result{Reason: SignedOut})
	w.exists(w.one, false)
	w.profiles(profile.Profile{ID: "one"})
	w.want(w.toOne(), Result{Reason: NoProject})
}

func TestStopsWithoutWriting(t *testing.T) {
	w := newWorld(t)
	w.put(filepath.Join(w.one, "ccd-session-presets.json"), `{"v2":[]}`)
	before := w.snapshot(w.one)
	if _, err := w.e.ToProfile("one"); !errors.Is(err, ErrFormat) {
		t.Fatal(err)
	}
	w.must(os.Remove(filepath.Join(w.one, "ccd-session-presets.json")))
	delete(before, filepath.Join(w.one, "ccd-session-presets.json"))
	freeSpace = func(string) (uint64, error) { return minFree - 1, nil }
	defer func() { freeSpace = fsx.Free }()
	if _, err := w.e.ToProfile("one"); !errors.Is(err, ErrDisk) {
		t.Fatal(err)
	}
	w.same(before, w.snapshot(w.one))
}

func TestOldConversationsMoveToCommonFolder(t *testing.T) {
	w := newWorld(t)
	own := filepath.Join(string(w.e.Dir), "profiles", "one", "code", "projects", "q")
	w.noScript = true
	w.card(w.one, B, "old", w.alpha, 5, nil)
	w.put(filepath.Join(own, "cli-old.jsonl"), "text")
	w.put(filepath.Join(own, "cli-old", "side.txt"), "side")
	w.put(filepath.Join(own, "cli-terminal.jsonl"), "text")
	w.toOne()
	common := filepath.Join(w.e.ClaudeHome, "projects", "q")
	w.exists(filepath.Join(common, "cli-old.jsonl"), true)
	w.exists(filepath.Join(common, "cli-old", "side.txt"), true)
	w.exists(filepath.Join(own, "cli-old.jsonl"), false)
	w.exists(filepath.Join(own, "cli-terminal.jsonl"), true)
}

func TestOtherProfiles(t *testing.T) {
	w := newWorld(t)
	two, three := w.e.desktop("two"), w.e.desktop("three")
	w.login(two, C)
	w.login(three, C)
	w.card(two, C, "d1", w.alpha, 1, nil)
	w.card(three, C, "t1", w.alpha, 1, nil)
	k := []string{Key(w.alpha)}
	w.profiles(profile.Profile{ID: "one", Shared: true, Projects: k}, profile.Profile{ID: "two", Shared: true, Projects: k}, profile.Profile{ID: "three"})
	w.toOne()
	w.exists(path(w.one, B, "d1"), true)
	w.exists(path(w.one, B, "t1"), false)
}

func TestKeepsThreeBackups(t *testing.T) {
	w := newWorld(t)
	backups := filepath.Join(string(w.e.Dir), "profiles", "one", "sauvegardes")
	w.put(filepath.Join(backups, "0-mine", "note.txt"), "not ours")
	for i := range int64(5) {
		w.card(w.main, A, "a1", w.alpha, 1000+i, nil)
		w.toOne()
	}
	entries, _ := os.ReadDir(backups)
	if len(entries) != 4 {
		t.Fatalf("%d folders", len(entries))
	}
}

func TestBackToMain(t *testing.T) {
	w := newWorld(t)
	w.hive(fields{"proprietaires": fields{"session:local_a1": A}, "importes": fields{A: []string{"session:old"}}, "keep": json.Number("1234567890123456789")})
	w.toOne()
	w.card(w.one, B, "n1", w.alpha, 700, nil)
	w.card(w.one, B, "n2", w.alpha, 700, nil)
	w.card(w.one, B, "n3", w.beta, 700, nil) // project not shared by the profile
	w.card(w.one, B, "a1", w.alpha, 800, fields{"title": "next"})
	before := w.snapshot(w.main, filepath.Dir(w.e.HivePath))
	w.mainOpen = true
	if _, err := w.e.ToMain(); !errors.Is(err, ErrMainOpen) {
		t.Fatal(err)
	}
	w.same(before, w.snapshot(w.main, filepath.Dir(w.e.HivePath)))
	w.mainOpen = false
	w.want(w.toMain(), Result{Added: 2, Updated: 1})
	c := w.read(path(w.main, A, "a1"))
	if c["title"] != "next" || c["remoteMcpServersConfig"].([]any)[0].(fields)["uuid"] != "connector-"+A {
		t.Fatal("wrong merge")
	}
	h := w.read(w.e.HivePath)
	owners, received := h["proprietaires"].(fields), h["importes"].(fields)[A]
	if owners["session:local_n1"] != B || owners["session:local_a1"] != A ||
		!reflect.DeepEqual(received, []any{"session:local_n1", "session:local_n2", "session:old"}) {
		t.Fatalf("origin not declared: %v %v", owners, received)
	}
	w.must(w.e.UndoMain())
	after := w.snapshot(w.main, filepath.Dir(w.e.HivePath))
	for p := range after {
		if strings.Contains(p, "sauvegardes") {
			delete(after, p)
		}
	}
	w.same(before, after)
	if err := w.e.UndoMain(); !errors.Is(err, ErrNoBackup) {
		t.Fatal(err)
	}
}

func TestBackToMainPerAccount(t *testing.T) {
	w := newWorld(t)
	w.login(w.main, C)
	w.login(w.main, A)
	w.toOne()
	w.card(w.one, B, "n1", w.alpha, 700, nil)
	w.want(w.toMain(), Result{Added: 1}) // C does not know the project
	w.exists(path(w.main, C, "n1"), false)
	w.hive(fields{"regles": fields{B + ">" + C: fields{Key(w.alpha): "partage"}, B + ">" + A: fields{Key(w.alpha): "bloque"}}})
	w.card(w.one, B, "n2", w.alpha, 700, nil)
	w.toMain()
	w.exists(path(w.main, C, "n1"), true)
	w.exists(path(w.main, A, "n2"), false)
}

func TestSeveralAccountsKeepTheirEnvironments(t *testing.T) {
	w := newWorld(t)
	w.toOne()
	w.login(w.main, C)
	w.login(w.main, A)
	w.card(w.main, C, "c1", w.alpha, 1, nil)
	w.must(os.Remove(filepath.Join(w.main, "ccd-session-presets.json")))
	before := w.snapshot(w.main)
	w.toMain()
	by := w.read(filepath.Join(w.main, "ccd-session-presets.json"))["byAccount"].(fields)
	for _, a := range []string{A, C} {
		if len(by[a].(fields)["presets"].([]any)) != 1 {
			t.Fatalf("%s lost its environment", a)
		}
	}
	w.must(w.e.UndoMain())
	w.same(before, w.snapshot(w.main))
}
