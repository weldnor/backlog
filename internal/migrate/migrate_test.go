package migrate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// oldBacklog is a backlog as a build before random identifiers left it: no
// config file, and tasks numbered 1, 2, 3, the third linking to the first.
func oldBacklog(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(st.ConfigPath()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	write(t, st, "todo", "001-first.md", legacyTask(1, "First", ""))
	write(t, st, "new", "002-second.md", legacyTask(2, "Second", ""))
	write(t, st, "done", "003-third.md", legacyTask(3, "Third", "  - type: blocked-by\n    id: 1\n  - type: related\n    id: 9\n"))
	return st
}

func legacyTask(id int, title, links string) string {
	l := "links: []\n"
	if links != "" {
		l = "links:\n" + links
	}
	return "---\nid: " + itoa(id) + "\ntitle: " + title + "\npriority: medium\ntags: []\n" + l +
		"metadata:\n  schema: 2\n  created: 2026-08-30T20:59:51Z\n  author: agent\n  refs: []\n---\nBody of " + title + ".\n"
}

func itoa(n int) string { return string(rune('0' + n)) }

func write(t *testing.T, st *store.Store, status, name, content string) string {
	t.Helper()
	dir := st.StatusPath(status)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunGivesEveryTaskARandomIdentifier(t *testing.T) {
	st := oldBacklog(t)

	res, err := Run(st)
	if err != nil {
		t.Fatal(err)
	}
	if res.FromVersion != store.RepoVersionSequential || res.ToVersion != store.RepoVersion || len(res.Renamed) != 3 {
		t.Fatalf("result = %+v", res)
	}
	if res.LinksRewritten != 1 {
		t.Errorf("links rewritten = %d, want 1 (the link to 9 names no task)", res.LinksRewritten)
	}

	byOld := map[string]string{}
	for _, r := range res.Renamed {
		byOld[r.Old] = r.New
	}
	tasks, err := st.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range tasks {
		if task.IsLegacyID(tk.ID) {
			t.Errorf("%s still carries a legacy number", tk.Path)
		}
		if byOld[tk.Meta.LegacyID] != tk.ID {
			t.Errorf("%s: legacy-id %q does not lead to %s", tk.Path, tk.Meta.LegacyID, tk.ID)
		}
		if filepath.Base(tk.Path) != tk.FileName() {
			t.Errorf("file %s was not renamed for its new identifier", tk.Path)
		}
		if !strings.HasPrefix(tk.Body, "Body of ") {
			t.Errorf("the body of %s was not kept: %q", tk.Path, tk.Body)
		}
		if tk.Title == "Third" {
			if tk.Status != task.StatusDone {
				t.Errorf("the third task moved out of done: %s", tk.Status)
			}
			want := []task.Link{{Type: task.LinkBlockedBy, ID: byOld["1"]}, {Type: task.LinkRelated, ID: "9"}}
			if len(tk.Links) != 2 || tk.Links[0] != want[0] || tk.Links[1] != want[1] {
				t.Errorf("links = %v, want %v", tk.Links, want)
			}
		}
	}

	cfg, err := st.ReadConfig()
	if err != nil || !cfg.Present || cfg.Version != store.RepoVersion {
		t.Errorf("config = %+v, %v; want version %d written", cfg, err, store.RepoVersion)
	}
	if _, err := os.Stat(journalPath(st)); !os.IsNotExist(err) {
		t.Errorf("the journal was left behind: %v", err)
	}
}

func TestRunIsIdempotent(t *testing.T) {
	st := oldBacklog(t)
	if _, err := Run(st); err != nil {
		t.Fatal(err)
	}
	res, err := Run(st)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed() {
		t.Errorf("a second run changed something: %+v", res)
	}
}

func TestRunOnAFreshBacklogOnlyConfirms(t *testing.T) {
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(st)
	if err != nil || res.Changed() {
		t.Errorf("Run = %+v, %v; want nothing to do", res, err)
	}
}

// A branch cut before the migration and merged after it brings a task with a
// sequential number, and links to the numbers the other tasks had then.
func TestRunConvertsTasksMergedAfterTheMigration(t *testing.T) {
	st := oldBacklog(t)
	first, err := Run(st)
	if err != nil {
		t.Fatal(err)
	}
	newOf := map[string]string{}
	for _, r := range first.Renamed {
		newOf[r.Old] = r.New
	}
	write(t, st, "todo", "004-from-an-old-branch.md",
		legacyTask(4, "From an old branch", "  - type: blocked-by\n    id: 2\n"))

	version, legacy, err := Status(st)
	if err != nil || version != store.RepoVersion || legacy != 1 {
		t.Fatalf("Status = %d, %d, %v; want current version and one legacy task", version, legacy, err)
	}
	res, err := Run(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Renamed) != 1 || res.Renamed[0].Old != "4" || res.LinksRewritten != 1 {
		t.Fatalf("result = %+v", res)
	}
	tk, err := st.Find(res.Renamed[0].New)
	if err != nil {
		t.Fatal(err)
	}
	if len(tk.Links) != 1 || tk.Links[0].ID != newOf["2"] {
		t.Errorf("links = %v, want the link to 2 to lead to %s", tk.Links, newOf["2"])
	}
}

func TestRunRefusesAmbiguousNumbers(t *testing.T) {
	st := oldBacklog(t)
	write(t, st, "todo", "001-a-copy.md", legacyTask(1, "A copy", ""))
	before, _ := os.ReadFile(filepath.Join(st.StatusPath("new"), "002-second.md"))

	_, err := Run(st)
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "number 1 names more than one task") {
		t.Fatalf("err = %v, want a refusal naming number 1", err)
	}
	after, _ := os.ReadFile(filepath.Join(st.StatusPath("new"), "002-second.md"))
	if string(after) != string(before) {
		t.Error("a refused migration still rewrote a task")
	}
	if cfg, _ := st.ReadConfig(); cfg.Present {
		t.Error("a refused migration still wrote the config file")
	}
}

func TestRunRefusesAnUnreadableFile(t *testing.T) {
	st := oldBacklog(t)
	write(t, st, "todo", "004-broken.md", "no frontmatter here\n")
	if _, err := Run(st); err == nil || !strings.Contains(err.Error(), "004-broken.md") {
		t.Fatalf("err = %v, want a refusal naming the broken file", err)
	}
}

// An interrupted run resumes with the identifiers it already handed out, so
// a link written before the interruption still leads somewhere.
func TestRunResumesFromTheJournal(t *testing.T) {
	st := oldBacklog(t)
	if err := writeJournal(st, map[string]string{"1": "q0001"}); err != nil {
		t.Fatal(err)
	}
	res, err := Run(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Renamed {
		if r.Old == "1" && r.New != "q0001" {
			t.Errorf("task 1 became %s, want the journalled q0001", r.New)
		}
	}
	if _, err := st.Find("q0001"); err != nil {
		t.Error(err)
	}
}

func TestRunRefusesANewerFormat(t *testing.T) {
	st := oldBacklog(t)
	if err := st.WriteConfig(store.RepoVersion + 1); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(st); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("err = %v, want a refusal for a newer format", err)
	}
}
