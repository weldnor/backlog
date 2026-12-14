package tui

import (
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/hooks"
	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
)

// captureStderr points os.Stderr at a file for the rest of the test and
// returns a function that reads what was written to it.
func captureStderr(t *testing.T) func() string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = f
	t.Cleanup(func() { os.Stderr = orig; f.Close() })
	return func() string {
		data, _ := os.ReadFile(f.Name())
		return string(data)
	}
}

func inFolder(t *testing.T, h *harness, id int, status string) {
	t.Helper()
	tk := h.find(id)
	if tk.Status != status || filepath.Base(filepath.Dir(tk.Path)) != status {
		t.Errorf("#%d is %s in folder %s, want %s", id, tk.Status, filepath.Dir(tk.Path), status)
	}
}

// --- 5.1: ops off the update loop, hook output in toasts ---

func TestHookOutputGoesToAToast(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	writeHook(t, h.st, "post-set", "notified the channel", 0)
	stderr := captureStderr(t)

	h.selectTask(1)
	h.press("s")
	_, cmd := h.m.Update(keyMsg("3"))
	if cmd == nil {
		t.Fatal("choosing doing returned no command")
	}
	// The change runs off the update loop: until its result arrives, the TUI
	// says it is working and keys still move the selection.
	if h.m.pending != 1 || !strings.Contains(h.screen(), "working") {
		t.Error("no sign of the change in progress")
	}
	h.press("j")
	if h.selected() == 1 {
		t.Error("navigation blocked while the change runs")
	}
	h.run(cmd)

	if !strings.Contains(h.toastsText(), "notified the channel") {
		t.Errorf("hook output not in a toast: %q", h.toastsText())
	}
	if got := stderr(); got != "" {
		t.Errorf("hook output reached the real stderr: %q", got)
	}
	inFolder(t, h, 1, task.StatusDoing)
}

func TestPreHookRefusal(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	writeHook(t, h.st, "pre-set", "frozen until the release", 1)
	stderr := captureStderr(t)
	h.selectTask(1)
	h.press("s")
	h.do("3")
	inFolder(t, h, 1, task.StatusTodo)
	if !strings.Contains(h.toastsText(), "frozen until the release") {
		t.Errorf("refusal toast %q lacks the hook's reason", h.toastsText())
	}
	if got := stderr(); got != "" {
		t.Errorf("hook output reached the real stderr: %q", got)
	}
}

func TestOutsideEditIsKept(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	desc := "Rewritten by an agent."
	if _, err := ops.Edit(h.st, io.Discard, "t0002", ops.EditChange{Description: &desc}); err != nil {
		t.Fatal(err)
	}
	h.selectTask(2)
	h.press("p")
	h.do("h")
	tk := h.find(2)
	if tk.Priority != task.PriorityHigh || strings.TrimSpace(tk.Body) != desc {
		t.Errorf("priority %s, body %q: the TUI's write lost one of the changes", tk.Priority, tk.Body)
	}
}

func TestTaskDeletedMeanwhile(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(2)
	if _, err := ops.Remove(h.st, io.Discard, "t0002"); err != nil {
		t.Fatal(err)
	}
	h.press("s")
	h.do("2")
	if !strings.Contains(h.toastsText(), "task t0002 no longer exists") {
		t.Errorf("toast %q", h.toastsText())
	}
	if h.selected() == 2 || h.m.find("t0002") != nil {
		t.Error("the deleted task is still shown")
	}
}

// --- 5.2: status and priority pickers ---

func TestSetStatus(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(1)
	h.press("s")
	if h.m.overlay != modeStatus || !strings.Contains(h.screen(), "Set status") {
		t.Fatal("s did not open the status picker")
	}
	h.do("3")
	inFolder(t, h, 1, task.StatusDoing)
	if !strings.Contains(h.toastsText(), "#t0001 → doing") {
		t.Errorf("toast %q", h.toastsText())
	}
	if h.selected() != 1 {
		t.Errorf("selection moved to #%d", h.selected())
	}
}

func TestSetPriority(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(2)
	h.press("p")
	h.do("h")
	tk := h.find(2)
	if tk.Priority != task.PriorityHigh || tk.Status != task.StatusNew {
		t.Errorf("priority %s status %s", tk.Priority, tk.Status)
	}
	if !strings.Contains(h.toastsText(), "#t0002 priority high") {
		t.Errorf("toast %q", h.toastsText())
	}
}

func TestLeavingDeclinedClearsTheReason(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(5)
	h.press("s")
	h.do("2")
	tk := h.find(5)
	if tk.Status != task.StatusTodo || tk.Reason != "" {
		t.Errorf("status %s reason %q", tk.Status, tk.Reason)
	}
}

// --- 5.3: declining needs a reason ---

func TestDecline(t *testing.T) {
	t.Run("empty reason cannot confirm", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{})
		h.selectTask(1)
		h.press("s", "5")
		if h.m.overlay != modeDecline {
			t.Fatal("choosing declined did not open the decline dialog")
		}
		if !strings.Contains(h.screen(), "a reason is required") {
			t.Error("the dialog does not say a reason is required")
		}
		h.typeText("   ")
		h.do("enter")
		if h.m.overlay != modeDecline {
			t.Error("enter with a blank reason closed the dialog")
		}
		inFolder(t, h, 1, task.StatusTodo)
	})
	t.Run("cancel", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{})
		h.selectTask(1)
		h.press("s", "5")
		h.typeText("not worth it")
		h.do("esc")
		tk := h.find(1)
		if h.m.overlay != "" || tk.Status != task.StatusTodo || tk.Reason != "" {
			t.Errorf("overlay %q status %s reason %q", h.m.overlay, tk.Status, tk.Reason)
		}
	})
	t.Run("confirm", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{})
		h.selectTask(1)
		h.press("s", "5")
		h.typeText("cannot reproduce")
		h.do("enter")
		tk := h.find(1)
		if tk.Status != task.StatusDeclined || tk.Reason != "cannot reproduce" {
			t.Errorf("status %s reason %q", tk.Status, tk.Reason)
		}
		inFolder(t, h, 1, task.StatusDeclined)
	})
}

// --- 5.4: the blocked-done refusal ---

func blockedDialog(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(7)
	h.press("s")
	h.do("4")
	if h.m.overlay != modeBlocked {
		t.Fatalf("marking #7 done did not open the blocked dialog (overlay %q, toasts %q)", h.m.overlay, h.toastsText())
	}
	s := h.screen()
	if !strings.Contains(s, "#t0007 cannot be marked done") || !strings.Contains(s, "blocked by #t0004 ◐ doing Board columns overflow") {
		t.Errorf("dialog does not name the blocker:\n%s", s)
	}
	inFolder(t, h, 7, task.StatusTodo)
	return h
}

func TestBlockedDone(t *testing.T) {
	t.Run("go to the blocker", func(t *testing.T) {
		h := blockedDialog(t)
		h.press("g")
		if h.m.overlay != "" || h.selected() != 4 {
			t.Errorf("overlay %q, selected #%d", h.m.overlay, h.selected())
		}
	})
	t.Run("unlink", func(t *testing.T) {
		h := blockedDialog(t)
		before := h.find(7)
		h.do("x")
		after := h.find(7)
		if len(after.Links) != 0 {
			t.Errorf("links after unlink: %v", after.Links)
		}
		if after.Status != before.Status || after.Title != before.Title || after.Priority != before.Priority || after.Body != before.Body {
			t.Errorf("unlink changed more than the link: %+v", after)
		}
		if !strings.Contains(h.toastsText(), "#t0007 no longer blocked by #t0004") {
			t.Errorf("toast %q", h.toastsText())
		}
	})
	t.Run("dismiss", func(t *testing.T) {
		h := blockedDialog(t)
		h.press("esc")
		tk := h.find(7)
		if h.m.overlay != "" || tk.Status != task.StatusTodo || len(tk.Links) != 1 {
			t.Errorf("overlay %q status %s links %v", h.m.overlay, tk.Status, tk.Links)
		}
	})
}

// --- 5.5: moving cards on the board ---

func TestBoardMoves(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	h.selectTask(1)
	h.do("L")
	inFolder(t, h, 1, task.StatusDoing)
	if h.selected() != 1 || h.m.boardCol != statusRank(task.StatusDoing) {
		t.Errorf("after L: #%d in column %d", h.selected(), h.m.boardCol)
	}
	h.do("H")
	inFolder(t, h, 1, task.StatusTodo)

	h.selectTask(6)
	h.do("L")
	if h.m.overlay != modeDecline {
		t.Fatal("L from done did not ask for a reason")
	}
	inFolder(t, h, 6, task.StatusDone)
	h.typeText("shipped elsewhere")
	h.do("enter")
	if tk := h.find(6); tk.Status != task.StatusDeclined || tk.Reason != "shipped elsewhere" {
		t.Errorf("status %s reason %q", tk.Status, tk.Reason)
	}

	h.selectTask(3)
	h.do("H") // already in the first column
	inFolder(t, h, 3, task.StatusNew)
}

// --- 5.6: rename, tags, assign, link, delete ---

func TestInPlaceEdits(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(2)

	h.press("r", "ctrl+u")
	h.typeText("Filter ignores tag case")
	h.do("enter")
	if got := h.find(2).Title; got != "Filter ignores tag case" {
		t.Errorf("rename: title %q", got)
	}

	h.press("t", "ctrl+u")
	h.typeText("#webui filter, search")
	h.do("enter")
	if got := h.find(2).Tags; !reflect.DeepEqual(got, []string{"filter", "search", "webui"}) && !reflect.DeepEqual(got, []string{"webui", "filter", "search"}) {
		t.Errorf("tags: %v", got)
	}

	h.press("@")
	h.typeText("dana")
	h.do("enter")
	if got := h.find(2).Assignee; got != "dana" {
		t.Errorf("assign: %q", got)
	}
	h.press("@", "ctrl+u")
	h.do("enter")
	if got := h.find(2).Assignee; got != "" {
		t.Errorf("unassign: %q", got)
	}

	h.press("+")
	h.typeText("blocked-by t0003")
	h.do("enter")
	if got := h.find(2).Links; !reflect.DeepEqual(got, []task.Link{{Type: task.LinkBlockedBy, ID: "t0003"}}) {
		t.Errorf("link add: %v", got)
	}
	h.press("+")
	h.typeText("-blocked-by t0003")
	h.do("enter")
	if got := h.find(2).Links; len(got) != 0 {
		t.Errorf("link remove: %v", got)
	}
	h.press("+")
	h.typeText("blocks-by 3")
	h.do("enter")
	if !strings.Contains(h.toastsText(), "unknown link type") {
		t.Errorf("bad link type: toast %q", h.toastsText())
	}

	// Esc in an input applies nothing.
	h.press("r", "ctrl+u")
	h.typeText("never applied")
	h.do("esc")
	if got := h.find(2).Title; got != "Filter ignores tag case" {
		t.Errorf("esc applied the rename: %q", got)
	}
}

func TestDelete(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(6)
	h.press("D")
	s := h.screen()
	if !strings.Contains(s, "Delete #t0006 Add a version command?") || !strings.Contains(s, "Declining it") {
		t.Errorf("confirmation does not name the task and point at declining:\n%s", s)
	}
	h.do("n")
	h.find(6)

	path := h.find(6).Path
	h.press("D")
	h.do("y")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file still there: %v", err)
	}
	if h.m.find("t0006") != nil || h.selected() == 6 {
		t.Error("#t0006 still shown")
	}
	h.press("tab")
	if strings.Contains(h.screen(), "Add a version command") {
		t.Error("#t0006 still on the board")
	}
}

// --- 5.7: the editor round-trip ---

func editorHarness(t *testing.T, exec func(*exec.Cmd, tea.ExecCallback) tea.Cmd) *harness {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exec == nil {
		exec = syncExec
	}
	h := newHarness(t, 150, 45, Options{Editor: exe, Exec: exec})
	h.selectTask(1)
	return h
}

func TestEditorRoundTrip(t *testing.T) {
	t.Setenv(fakeEditorEnv, "desc")
	var h *harness
	// While the editor is open, an agent lowers the priority.
	h = editorHarness(t, func(c *exec.Cmd, done tea.ExecCallback) tea.Cmd {
		if _, err := ops.SetPriority(h.st, io.Discard, "t0001", task.PriorityLow); err != nil {
			t.Fatal(err)
		}
		return syncExec(c, done)
	})
	before := h.find(1)
	h.do("e")
	after := h.find(1)
	if strings.TrimSpace(after.Body) != "Rewritten in the editor." {
		t.Errorf("description %q", after.Body)
	}
	if after.Priority != task.PriorityLow {
		t.Errorf("the outside priority change was overwritten: %s", after.Priority)
	}
	if after.Title != before.Title || !reflect.DeepEqual(after.Tags, before.Tags) || after.Assignee != before.Assignee || after.Status != before.Status {
		t.Errorf("other fields changed: %+v", after)
	}
	if !strings.Contains(h.toastsText(), "#t0001 wrote description") {
		t.Errorf("toast %q does not name the field written", h.toastsText())
	}
	if h.m.editErr != nil {
		t.Error("edit state left behind")
	}
}

func TestEditorInvalidEdit(t *testing.T) {
	t.Setenv(fakeEditorEnv, "break")
	h := editorHarness(t, nil)
	orig, err := os.ReadFile(h.find(1).Path)
	if err != nil {
		t.Fatal(err)
	}
	h.do("e")
	if h.m.overlay != modeEditErr {
		t.Fatalf("broken frontmatter did not open the edit-failed dialog (toasts %q)", h.toastsText())
	}
	s := h.screen()
	if !strings.Contains(s, "file is unchanged") || !strings.Contains(s, "reopen the editor") || !strings.Contains(s, "discard") {
		t.Errorf("dialog:\n%s", s)
	}
	now, _ := os.ReadFile(h.find(1).Path)
	if string(now) != string(orig) {
		t.Error("the task's file changed")
	}

	// Reopen: the same copy, broken frontmatter and all, so the person can
	// repair it; this time they do, and change the description too.
	t.Setenv(fakeEditorEnv, "fix")
	h.do("r")
	if h.m.overlay == modeEditErr {
		t.Fatalf("reopened edit still failing: %s", h.m.editErr.msg)
	}
	after := h.find(1)
	if strings.TrimSpace(after.Body) != "Rewritten in the editor." || after.Title != "Watcher misses renames on Windows" {
		t.Errorf("after reopen: title %q body %q", after.Title, after.Body)
	}
}

func TestEditorDiscard(t *testing.T) {
	t.Setenv(fakeEditorEnv, "break")
	h := editorHarness(t, nil)
	orig, _ := os.ReadFile(h.find(1).Path)
	h.do("e")
	tmp := h.m.editErr.tmp
	h.press("d")
	if h.m.overlay != "" || h.m.editErr != nil {
		t.Error("d did not discard")
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Error("temporary copy left behind")
	}
	now, _ := os.ReadFile(h.find(1).Path)
	if string(now) != string(orig) {
		t.Error("the task's file changed")
	}
}

func TestEditorNoChange(t *testing.T) {
	t.Setenv(fakeEditorEnv, "same")
	h := editorHarness(t, nil)
	orig, _ := os.ReadFile(h.find(1).Path)
	h.do("e")
	now, _ := os.ReadFile(h.find(1).Path)
	if string(now) != string(orig) || !strings.Contains(h.toastsText(), "no changes") {
		t.Errorf("toast %q", h.toastsText())
	}
}

// --- 5.8: copy and open ---

func TestCopyEmitsOSC52(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(4)
	_, out := runProgram(t, h.m, 150, 45, []string{"y", "Y"})
	for _, s := range []string{"t0004", ".backlog/tasks/doing/" + filepath.Base(h.find(4).Path)} {
		seq := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(s))
		if !strings.Contains(string(out), seq) {
			t.Errorf("no OSC52 sequence for %q in the output", s)
		}
	}
}

func TestOpenFirstFile(t *testing.T) {
	var opened []string
	h := newHarness(t, 150, 45, Options{Open: func(p string) error { opened = append(opened, p); return nil }})
	h.selectTask(1)
	h.press("o")
	want := filepath.Join(h.st.Project, "internal", "store", "store.go")
	if len(opened) != 1 || opened[0] != want {
		t.Errorf("opened %v, want %s", opened, want)
	}
	h.selectTask(2)
	h.press("o")
	if len(opened) != 1 || !strings.Contains(h.toastsText(), "#t0002 records no files") {
		t.Errorf("opened %v, toast %q", opened, h.toastsText())
	}
}

// A change the edited copy asks for that ops refuses (here a pre-edit hook)
// lands in the same reopen-or-discard dialog, with the file untouched.
func TestEditorRefusedChange(t *testing.T) {
	t.Setenv(fakeEditorEnv, "desc")
	h := editorHarness(t, nil)
	writeHook(t, h.st, hooks.PreEdit, "descriptions are frozen", 1)
	orig, _ := os.ReadFile(h.find(1).Path)
	h.do("e")
	if h.m.overlay != modeEditErr {
		t.Fatalf("refused edit did not open the edit-failed dialog (toasts %q)", h.toastsText())
	}
	if !strings.Contains(h.screen(), "descriptions are frozen") {
		t.Errorf("dialog does not show the hook's reason:\n%s", h.screen())
	}
	now, _ := os.ReadFile(h.find(1).Path)
	if string(now) != string(orig) {
		t.Error("the task's file changed")
	}
	h.press("d")
	if h.m.editErr != nil {
		t.Error("discard left the edit state behind")
	}
}
