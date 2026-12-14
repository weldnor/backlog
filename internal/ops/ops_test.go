package ops

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/weldnor/backlog/internal/hooks"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	return st
}

func add(t *testing.T, st *store.Store, title string) *task.Task {
	t.Helper()
	tk := task.New(title, "", nil, nil, nil, task.AuthorAgent, task.DefaultPriority, task.Source{}, time.Now())
	if err := st.Create(tk); err != nil {
		t.Fatalf("Create(%q): %v", title, err)
	}
	return tk
}

func find(t *testing.T, st *store.Store, id string) *task.Task {
	t.Helper()
	tk, err := st.Find(id)
	if err != nil {
		t.Fatalf("Find(%v): %v", id, err)
	}
	return tk
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// writeHook installs a hook for event that prints line and exits with code,
// in whichever shape runs on this platform.
func writeHook(t *testing.T, st *store.Store, event, line string, code int) {
	t.Helper()
	dir := hooks.Dir(st.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var path, body string
	if runtime.GOOS == "windows" {
		path = filepath.Join(dir, event+".cmd")
		body = "@echo off\r\necho " + line + "\r\nexit /b " + strconv.Itoa(code) + "\r\n"
	} else {
		path = filepath.Join(dir, event)
		body = "#!/bin/sh\necho '" + line + "'\nexit " + strconv.Itoa(code) + "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDeclineNeedsAReason(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")

	for name, call := range map[string]func() (*task.Task, error){
		"SetStatus": func() (*task.Task, error) { return SetStatus(st, nil, tk.ID, task.StatusDeclined) },
		"Decline":   func() (*task.Task, error) { return Decline(st, nil, tk.ID, "   ") },
	} {
		_, err := call()
		var inv *InvalidError
		if !errors.As(err, &inv) || inv.Rule != RuleDeclineNeedsReason {
			t.Fatalf("%s: got %v, want a decline-needs-reason refusal", name, err)
		}
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: error does not match ErrInvalid", name)
		}
	}
	if got := find(t, st, tk.ID); got.Status != task.StatusNew {
		t.Fatalf("status = %s, want it unchanged", got.Status)
	}

	got, err := Decline(st, nil, tk.ID, "not worth it")
	if err != nil {
		t.Fatalf("Decline: %v", err)
	}
	if got.Status != task.StatusDeclined || got.Reason != "not worth it" {
		t.Fatalf("got %s/%q, want declined with the reason", got.Status, got.Reason)
	}
	if filepath.Base(filepath.Dir(got.Path)) != task.StatusDeclined {
		t.Fatalf("file is in %s, want the declined folder", got.Path)
	}
}

func TestReasonOnlyForADeclinedTask(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")
	_, err := ReviseReason(st, nil, tk.ID, "why")
	var inv *InvalidError
	if !errors.As(err, &inv) || inv.Rule != RuleReasonNotDeclined {
		t.Fatalf("got %v, want a reason-not-declined refusal", err)
	}
}

func TestLeavingDeclinedClearsTheReason(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")
	if _, err := Decline(st, nil, tk.ID, "duplicate"); err != nil {
		t.Fatal(err)
	}
	got, err := SetStatus(st, nil, tk.ID, task.StatusTodo)
	if err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if got.Reason != "" || find(t, st, tk.ID).Reason != "" {
		t.Fatalf("reason = %q, want it cleared on leaving declined", got.Reason)
	}
	if strings.Contains(readFile(t, got.Path), "duplicate") {
		t.Fatal("the reason is still in the file")
	}
}

func TestBlockedDoneIsRefused(t *testing.T) {
	st := newStore(t)
	blocker := add(t, st, "lands first")
	blocked := add(t, st, "lands second")
	if _, err := SetStatus(st, nil, blocker.ID, task.StatusDoing); err != nil {
		t.Fatal(err)
	}
	if _, err := LinkAdd(st, nil, blocked.ID, task.Link{Type: task.LinkBlockedBy, ID: blocker.ID}); err != nil {
		t.Fatal(err)
	}

	_, err := SetStatus(st, nil, blocked.ID, task.StatusDone)
	var be *BlockedError
	if !errors.As(err, &be) {
		t.Fatalf("got %v, want a BlockedError", err)
	}
	if len(be.Blockers) != 1 || be.Blockers[0].ID != blocker.ID || be.Blockers[0].Status != task.StatusDoing {
		t.Fatalf("blockers = %+v, want task %v (doing)", be.Blockers, blocker.ID)
	}
	want := "task t0002 cannot be marked done: blocked by task t0001 (doing); finish, decline, or unlink it first"
	if err.Error() != want {
		t.Fatalf("message = %q, want %q", err.Error(), want)
	}
	if got := find(t, st, blocked.ID); got.Status != task.StatusNew {
		t.Fatalf("status = %s, want it unchanged", got.Status)
	}

	// Unlinking is the way out, and it goes through the same path.
	if _, err := LinkRemove(st, nil, blocked.ID, task.Link{Type: task.LinkBlockedBy, ID: blocker.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := SetStatus(st, nil, blocked.ID, task.StatusDone); err != nil {
		t.Fatalf("SetStatus after unlinking: %v", err)
	}
}

func TestPreHookVetoLeavesTheFileUnchanged(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")
	before := readFile(t, tk.Path)
	writeHook(t, st, hooks.PreSet, "not on a Friday", 1)

	var diag bytes.Buffer
	_, err := SetStatus(st, &diag, tk.ID, task.StatusTodo)
	if !errors.Is(err, ErrHookRefused) {
		t.Fatalf("got %v, want a hook refusal", err)
	}
	if !strings.Contains(diag.String(), "not on a Friday") {
		t.Fatalf("diag = %q, want the hook's output", diag.String())
	}
	if got := readFile(t, tk.Path); got != before {
		t.Fatalf("file changed after a refusal:\n%s", got)
	}
	if got := find(t, st, tk.ID); got.Status != task.StatusNew {
		t.Fatalf("status = %s, want it unchanged", got.Status)
	}
}

func TestPostHookOutputGoesToTheDiagnosticsWriter(t *testing.T) {
	st := newStore(t)
	writeHook(t, st, hooks.PostAdd, "announced", 0)
	var diag bytes.Buffer
	if _, err := Add(st, &diag, AddRequest{Title: "x", Author: task.AuthorHuman}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diag.String(), "announced") {
		t.Fatalf("diag = %q, want the post-add hook's output", diag.String())
	}
}

func TestAChangeToAMissingTaskIsRefused(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")
	if _, err := Remove(st, nil, tk.ID); err != nil {
		t.Fatal(err)
	}
	_, err := SetStatus(st, nil, tk.ID, task.StatusTodo)
	if !errors.Is(err, ErrNoSuchTask) {
		t.Fatalf("got %v, want ErrNoSuchTask", err)
	}
}

// TestOutsideEditIsKept is the TUI's freshness guarantee: a caller holding an
// old copy of a task changes one field, and an edit made to another field in
// the meantime survives, because ops re-reads before it writes.
func TestOutsideEditIsKept(t *testing.T) {
	st := newStore(t)
	tk := add(t, st, "a finding")
	stale := find(t, st, tk.ID) // what a long-running caller holds

	desc := "found by an agent"
	if _, err := Edit(st, nil, tk.ID, EditChange{Description: &desc}); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPriority(st, nil, stale.ID, task.PriorityHigh); err != nil {
		t.Fatal(err)
	}

	got := find(t, st, tk.ID)
	if got.Priority != task.PriorityHigh {
		t.Fatalf("priority = %s, want high", got.Priority)
	}
	if strings.TrimSpace(got.Body) != desc {
		t.Fatalf("description = %q, want the outside edit kept", got.Body)
	}
}

func TestAddRecordsEverything(t *testing.T) {
	st := newStore(t)
	got, err := Add(st, nil, AddRequest{
		Title: "Watcher misses renames", Tags: []string{"tui"}, Priority: task.PriorityHigh,
		Assignee: "anton", Status: task.StatusTodo, Author: task.AuthorHuman,
	})
	if err != nil {
		t.Fatal(err)
	}
	back := find(t, st, got.ID)
	if back.Status != task.StatusTodo || back.Priority != task.PriorityHigh || back.Assignee != "anton" ||
		back.Meta.Author != task.AuthorHuman || len(back.Tags) != 1 || back.Tags[0] != "tui" {
		t.Fatalf("got %+v", back)
	}
	if _, err := Add(st, nil, AddRequest{Title: "  "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty title: got %v, want ErrInvalid", err)
	}
}

func TestTagRenameAndRemove(t *testing.T) {
	st := newStore(t)
	a := add(t, st, "a")
	b := add(t, st, "b")
	for _, id := range []string{a.ID, b.ID} {
		tags := []string{"UI", "cli"}
		if _, err := Edit(st, nil, id, EditChange{Tags: &tags}); err != nil {
			t.Fatal(err)
		}
	}
	changed, err := TagRename(st, nil, "ui", "webui")
	if err != nil || len(changed) != 2 {
		t.Fatalf("TagRename: %v, %d changed", err, len(changed))
	}
	if got := find(t, st, a.ID).Tags; strings.Join(got, ",") != "cli,webui" {
		t.Fatalf("tags = %v", got)
	}
	changed, err = TagRemove(st, nil, "CLI")
	if err != nil || len(changed) != 2 {
		t.Fatalf("TagRemove: %v, %d changed", err, len(changed))
	}
	if got := find(t, st, b.ID).Tags; strings.Join(got, ",") != "webui" {
		t.Fatalf("tags = %v", got)
	}
}
