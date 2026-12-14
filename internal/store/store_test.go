package store

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/weldnor/backlog/internal/task"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	st, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	return st
}

func add(t *testing.T, st *Store, title string) *task.Task {
	t.Helper()
	tk := task.New(title, "", nil, nil, nil, task.AuthorAgent, task.DefaultPriority, task.Source{}, time.Now())
	if err := st.Create(tk); err != nil {
		t.Fatalf("Create(%q): %v", title, err)
	}
	return tk
}

func TestDiscoverFromNestedDirectory(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "internal", "session")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	st, err := Discover(nested)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if st.Root != filepath.Join(root, DirName) {
		t.Errorf("Root = %q, want the backlog at the project root", st.Root)
	}
}

func TestDiscoverReportsNoBacklog(t *testing.T) {
	// t.TempDir sits under the system temp directory, which has no backlog in
	// it or above it.
	if _, err := Discover(t.TempDir()); err == nil {
		t.Fatal("expected an error when there is no backlog anywhere in the tree")
	} else if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDiscoverPrefersTheNearestBacklog(t *testing.T) {
	outer := t.TempDir()
	if _, err := Init(outer); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(outer, "vendor", "nested-project")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(inner); err != nil {
		t.Fatal(err)
	}

	st, err := Discover(inner)
	if err != nil {
		t.Fatal(err)
	}
	if st.Root != filepath.Join(inner, DirName) {
		t.Errorf("Root = %q, want the nested backlog", st.Root)
	}
}

func TestInitIsIdempotent(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "An existing task")
	before, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Init(st.Project); err != nil {
		t.Fatalf("second Init: %v", err)
	}

	after, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatalf("the task did not survive a second init: %v", err)
	}
	if string(after) != string(before) {
		t.Error("re-running init changed an existing task")
	}
}

func TestCreateAllocatesARandomIdentifier(t *testing.T) {
	// Not newStore: this one draws real random identifiers.
	st, err := Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first := add(t, st, "First")
	if id, ok := task.NormalizeID(first.ID); !ok || id != first.ID || task.IsLegacyID(first.ID) {
		t.Fatalf("id = %q, want a random identifier", first.ID)
	}
	if want := first.ID + "-first.md"; filepath.Base(first.Path) != want {
		t.Errorf("file name = %q, want %s", filepath.Base(first.Path), want)
	}
	second := add(t, st, "Second")
	if second.ID == first.ID {
		t.Errorf("two tasks got identifier %q", first.ID)
	}
}

func TestCreateSkipsAnIdentifierInUse(t *testing.T) {
	st := newStore(t)
	first := add(t, st, "First")
	// Draw the same identifier again, as two branches might: Create must
	// notice it is taken and draw another.
	defer task.UseSequentialIDsForTest()()
	second := add(t, st, "Second")
	if first.ID != "t0001" || second.ID != "t0002" {
		t.Errorf("ids = %q, %q; want t0001 then t0002", first.ID, second.ID)
	}
}

func TestCreateHandlesTitlesThatReduceToNothing(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "!!! ???")
	if filepath.Base(tk.Path) != "t0001.md" {
		t.Errorf("file name = %q, want t0001.md", filepath.Base(tk.Path))
	}
	if _, err := st.Find("t0001"); err != nil {
		t.Errorf("the task is not findable: %v", err)
	}
	if _, err := st.Find("T0001"); err != nil {
		t.Errorf("the task is not findable in upper case: %v", err)
	}
}

func TestFindResolvesAMigratedTasksOldNumber(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Migrated")
	tk.Meta.LegacyID = "7"
	if err := st.Save(tk); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"7", "007"} {
		got, err := st.Find(q)
		if err != nil || got.ID != tk.ID {
			t.Errorf("Find(%q) = %v, %v; want %s", q, got, err, tk.ID)
		}
	}
	if _, err := st.Find("8"); err == nil {
		t.Error("Find(8) found a task")
	}
}

// Identifiers are claimed by an exclusive create, so parallel captures cannot
// collide however closely they are interleaved.
func TestConcurrentCreatesGetDistinctIdentifiers(t *testing.T) {
	st := newStore(t)
	const n = 12
	// Every goroutine draws from the same few identifiers, so that they
	// really do race for each one rather than relying on randomness to keep
	// them apart.
	var draws atomic.Int64
	defer task.SetIDGeneratorForTest(func() string {
		return fmt.Sprintf("t%04d", draws.Add(1)%n+1)
	})()

	var wg sync.WaitGroup
	ids := make([]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			tk := task.New("Concurrent finding", "", nil, nil, nil, task.AuthorAgent, task.DefaultPriority, task.Source{}, time.Now())
			if err := st.Create(tk); err != nil {
				errs[i] = err
				return
			}
			ids[i] = tk.ID
		}(i)
	}
	close(start)
	wg.Wait()

	seen := map[string]bool{}
	for i, id := range ids {
		if errs[i] != nil {
			t.Fatalf("Create: %v", errs[i])
		}
		if id == "" {
			t.Fatalf("goroutine %d produced no identifier", i)
		}
		if seen[id] {
			t.Errorf("identifier %v was allocated twice", id)
		}
		seen[id] = true
	}

	// No write was lost: every task is on disk and readable.
	tasks, err := st.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != n {
		t.Errorf("found %d tasks on disk, want %d", len(tasks), n)
	}
}

// allTaskFiles lists every task file in the tree, status folders and the old
// flat layout alike.
func allTaskFiles(t *testing.T, st *Store) []string {
	t.Helper()
	files, err := st.taskFiles()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.path())
	}
	return out
}

func TestInitCreatesAFolderPerStatus(t *testing.T) {
	st := newStore(t)
	for _, status := range task.Statuses {
		info, err := os.Stat(st.StatusPath(status))
		if err != nil || !info.IsDir() {
			t.Errorf("tasks/%s/ was not created: %v", status, err)
		}
	}
}

func TestCreatePutsANewTaskInTheNewFolder(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Fresh finding")
	if want := filepath.Join(st.StatusPath(task.StatusNew), "t0001-fresh-finding.md"); tk.Path != want {
		t.Errorf("Path = %q, want %q", tk.Path, want)
	}
}

func TestSaveMovesTheTaskToTheFolderForItsStatus(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Travelling task")

	for _, step := range []struct {
		status string
		reason string
	}{
		{task.StatusTodo, ""},
		{task.StatusDone, ""},
		{task.StatusDeclined, "not worth the churn"},
		{task.StatusDoing, ""},
	} {
		tk.Status = step.status
		tk.Reason = step.reason
		if err := st.Save(tk); err != nil {
			t.Fatalf("Save(%s): %v", step.status, err)
		}
		if want := filepath.Join(st.StatusPath(step.status), "t0001-travelling-task.md"); tk.Path != want {
			t.Errorf("a %s task is at %q, want %q", step.status, tk.Path, want)
		}
		if files := allTaskFiles(t, st); len(files) != 1 {
			t.Errorf("after moving to %s the tree holds %v, want a single file", step.status, files)
		}
	}
}

func TestSaveKeepsADeclinedTaskFindable(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Declined task")

	tk.Status = task.StatusDeclined
	tk.Reason = "not worth the churn"
	if err := st.Save(tk); err != nil {
		t.Fatal(err)
	}
	found, err := st.Find(tk.ID)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if found.Status != task.StatusDeclined || found.Reason != "not worth the churn" {
		t.Errorf("read back status %q reason %q", found.Status, found.Reason)
	}
}

func TestSaveRenamesWhenTheTitleChanges(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Old title")
	tk.Title = "New title"
	if err := st.Save(tk); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(tk.Path) != "t0001-new-title.md" {
		t.Errorf("file name = %q, want t0001-new-title.md", filepath.Base(tk.Path))
	}
	if files := allTaskFiles(t, st); len(files) != 1 {
		t.Errorf("the old file was left behind: %v", files)
	}
}

func TestOldLayoutTasksAreStillReadAndMovedOnSave(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Old layout task")
	legacy := filepath.Join(st.TasksPath(), filepath.Base(tk.Path))
	if err := os.Rename(tk.Path, legacy); err != nil {
		t.Fatal(err)
	}

	files, err := st.LegacyFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != legacy {
		t.Fatalf("LegacyFiles = %v, want [%s]", files, legacy)
	}
	found, err := st.Find(tk.ID)
	if err != nil {
		t.Fatalf("an old-layout task must still be found: %v", err)
	}

	// Identifiers stay unique across both layouts: drawing t0001 again
	// finds it taken by the old-layout file.
	defer task.UseSequentialIDsForTest()()
	next := add(t, st, "Another task")
	if next.ID != "t0002" {
		t.Errorf("next id = %v, want 2", next.ID)
	}

	found.Status = task.StatusTodo
	if err := st.Save(found); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(st.StatusPath(task.StatusTodo), "t0001-old-layout-task.md"); found.Path != want {
		t.Errorf("Path = %q, want %q", found.Path, want)
	}
	if files, _ := st.LegacyFiles(); len(files) != 0 {
		t.Errorf("the old-layout file was left behind: %v", files)
	}
}

// previousFormat is a task file as the format before schema 2 wrote it, with
// the status recorded in the frontmatter.
const previousFormat = `---
id: 1
title: Previous format
status: doing
priority: high
tags: []
links: []
metadata:
  schema: 1
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`

func writeRaw(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readRaw(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestOldLayoutStatusFieldPicksTheFolderAndIsDropped(t *testing.T) {
	st := newStore(t)
	legacy := writeRaw(t, st.TasksPath(), "001-previous-format.md", previousFormat)

	found, err := st.Find("1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Status != task.StatusDoing {
		t.Fatalf("an old-layout task reads status %q, want the doing its field declares", found.Status)
	}
	if err := st.Save(found); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(st.StatusPath(task.StatusDoing), "001-previous-format.md")
	if found.Path != want {
		t.Errorf("Path = %q, want %q", found.Path, want)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Error("the old-layout file was left behind")
	}
	if got := readRaw(t, want); strings.Contains(got, "status:") || !strings.Contains(got, "  schema: 2\n") {
		t.Errorf("the moved file still carries a status field or the old format:\n%s", got)
	}
}

func TestAFileMovedByHandTakesTheStatusOfItsNewFolder(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "Moved by hand")
	moved := filepath.Join(st.StatusPath(task.StatusDoing), filepath.Base(tk.Path))
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tk.Path, moved); err != nil {
		t.Fatal(err)
	}
	found, err := st.Find(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.Status != task.StatusDoing {
		t.Errorf("Status = %q, want doing, the folder the file was moved to", found.Status)
	}
}

func TestAnUnrelatedWriteDropsALeftoverStatusFieldInPlace(t *testing.T) {
	st := newStore(t)
	// The field disagrees with the folder: the folder is what counts.
	path := writeRaw(t, st.StatusPath(task.StatusTodo), "001-previous-format.md", previousFormat)

	found, err := st.Find("1")
	if err != nil {
		t.Fatal(err)
	}
	if found.Status != task.StatusTodo {
		t.Fatalf("Status = %q, want the folder's todo", found.Status)
	}
	found.Priority = task.PriorityLow
	if err := st.Save(found); err != nil {
		t.Fatal(err)
	}
	if found.Path != path {
		t.Errorf("an unrelated write moved the file to %q", found.Path)
	}
	got := readRaw(t, path)
	if strings.Contains(got, "status:") || !strings.Contains(got, "priority: low\n") || !strings.Contains(got, "  schema: 2\n") {
		t.Errorf("the rewrite kept the status field, lost the change or kept the old format:\n%s", got)
	}
	if found.HasStatusField || found.Meta.Schema != task.SchemaVersion {
		t.Errorf("the in-memory task was not brought in line with the file: %+v", found)
	}
}

func TestWriteFileAtomicLeavesNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "task.md")
	if err := WriteFileAtomic(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("second")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second" {
		t.Errorf("content = %q, want the complete new version", got)
	}
	// The temporary file must not be left lying around for the scan to find.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the task file", len(entries))
	}
}

func TestFindAcrossStatuses(t *testing.T) {
	st := newStore(t)
	active := add(t, st, "Active")
	done := add(t, st, "Done")
	done.Status = task.StatusDone
	if err := st.Save(done); err != nil {
		t.Fatal(err)
	}

	if got, err := st.Find(active.ID); err != nil || got.Title != "Active" {
		t.Errorf("Find(active) = %v, %v", got, err)
	}
	if got, err := st.Find(done.ID); err != nil || got.Title != "Done" {
		t.Errorf("Find(done) = %v, %v", got, err)
	}
	if _, err := st.Find("t0099"); err == nil {
		t.Error("expected an error for an unknown identifier")
	}
}

func TestProvenanceInAGitRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-b", "trunk"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"commit", "--allow-empty", "-m", "first"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git %v failed, skipping: %v: %s", args, err, out)
		}
	}

	src := Provenance(dir)
	if src.Branch != "trunk" {
		t.Errorf("Branch = %q, want trunk", src.Branch)
	}
	if len(src.Commit) < 7 {
		t.Errorf("Commit = %q, want a commit hash", src.Commit)
	}
}

// Capture must never fail because provenance was unavailable.
func TestProvenanceOutsideAGitRepositoryIsSilent(t *testing.T) {
	src := Provenance(t.TempDir())
	if !src.Empty() {
		t.Errorf("Provenance outside a repository returned %+v, want nothing", src)
	}
}

func TestStrayFiles(t *testing.T) {
	st := newStore(t)
	add(t, st, "A real task")
	if err := os.WriteFile(filepath.Join(st.TasksPath(), "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.TasksPath(), ".keep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.StatusPath(task.StatusTodo), "draft.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(st.TasksPath(), "archive"), 0o755); err != nil {
		t.Fatal(err)
	}

	strays, err := st.StrayFiles()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(st.TasksPath(), "archive"),
		filepath.Join(st.TasksPath(), "notes.txt"),
		filepath.Join(st.StatusPath(task.StatusTodo), "draft.txt"),
	}
	if len(strays) != len(want) {
		t.Fatalf("StrayFiles = %v, want %v", strays, want)
	}
	for i := range want {
		if strays[i] != want[i] {
			t.Errorf("StrayFiles = %v, want %v", strays, want)
			break
		}
	}
}

func TestInitStampsANewBacklogWithTheCurrentFormat(t *testing.T) {
	st := newStore(t)
	cfg, err := st.ReadConfig()
	if err != nil || !cfg.Present || cfg.Version != RepoVersion {
		t.Fatalf("config = %+v, %v; want version %d", cfg, err, RepoVersion)
	}
}

// Re-running init over a backlog that predates the config file must not
// claim a migration that never ran.
func TestInitLeavesAnOlderBacklogUnstamped(t *testing.T) {
	st := newStore(t)
	add(t, st, "An existing task")
	if err := os.Remove(st.ConfigPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(st.Project); err != nil {
		t.Fatal(err)
	}
	cfg, err := st.ReadConfig()
	if err != nil || cfg.Present || cfg.Version != RepoVersionSequential {
		t.Errorf("config = %+v, %v; want none, read as version %d", cfg, err, RepoVersionSequential)
	}
}

func TestReadConfigRejectsAMalformedFile(t *testing.T) {
	st := newStore(t)
	for _, content := range []string{"", "version: two\n", "- a list\n", "other: 1\n"} {
		if err := os.WriteFile(st.ConfigPath(), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ReadConfig(); err == nil {
			t.Errorf("ReadConfig accepted %q", content)
		}
	}
	// A setting this build does not know is left for a newer one.
	if err := os.WriteFile(st.ConfigPath(), []byte("version: 2\nsomething: new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg, err := st.ReadConfig(); err != nil || cfg.Version != 2 {
		t.Errorf("config = %+v, %v", cfg, err)
	}
}
