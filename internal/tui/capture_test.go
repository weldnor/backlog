package tui

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/weldnor/backlog/internal/hooks"
	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
)

func count(t *testing.T, h *harness) int {
	t.Helper()
	all, err := h.st.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	return len(all)
}

// --- 6.1: quick capture ---

func TestCaptureWithTokens(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	writeHook(t, h.st, hooks.PostAdd, "posted to the channel", 0)
	stderr := captureStderr(t)
	h.press("a")
	if h.m.overlay != modeCapture {
		t.Fatal("a did not open capture")
	}
	h.typeText("Watcher misses renames #tui !high @anton >todo")
	s := h.screen()
	for _, want := range []string{"title     Watcher misses renames", "priority  ▲ high", "tags      #tui", "assignee  anton", "status    ○ todo", "author: human"} {
		if !strings.Contains(s, want) {
			t.Errorf("live parse lacks %q", want)
		}
	}
	h.press("tab")
	h.typeText("Seen twice today.")
	h.do("enter")

	if h.m.overlay != "" {
		t.Fatalf("capture still open: %q", h.m.cap.err)
	}
	tk := h.find(8)
	want := struct{ title, prio, who, status, author, body string }{"Watcher misses renames", task.PriorityHigh, "anton", task.StatusTodo, task.AuthorHuman, "Seen twice today."}
	got := struct{ title, prio, who, status, author, body string }{tk.Title, tk.Priority, tk.Assignee, tk.Status, tk.Meta.Author, strings.TrimSpace(tk.Body)}
	if got != want || !reflect.DeepEqual(tk.Tags, []string{"tui"}) {
		t.Errorf("created %+v tags %v, want %+v", got, tk.Tags, want)
	}
	if h.selected() != 8 {
		t.Errorf("selected #%d, want the new #8", h.selected())
	}
	if !strings.Contains(h.toastsText(), "posted to the channel") {
		t.Errorf("post-add output not in a toast: %q", h.toastsText())
	}
	if got := stderr(); got != "" {
		t.Errorf("hook output reached the real stderr: %q", got)
	}
}

func TestCaptureDuplicates(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("a")
	h.typeText("flaky end-to-end")
	s := h.screen()
	if !strings.Contains(s, "MAYBE ALREADY RECORDED") || !strings.Contains(s, "Flaky end-to-end serve test  declined") {
		t.Fatalf("declined duplicate not listed:\n%s", s)
	}
	h.press("down")
	h.do("enter")
	if h.m.overlay != "" || !h.m.detail || h.selected() != 5 {
		t.Errorf("overlay %q detail %v selected #%d: the duplicate was not opened", h.m.overlay, h.m.detail, h.selected())
	}
	if count(t, h) != len(fixture) {
		t.Error("opening a duplicate saved a task")
	}
}

func TestCaptureRefusesAnEmptyTitle(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("a")
	h.typeText("#tui !high")
	h.do("enter")
	if h.m.overlay != modeCapture || !strings.Contains(h.screen(), "a title is required") {
		t.Error("empty title was not refused in place")
	}
	if count(t, h) != len(fixture) {
		t.Error("a task was saved")
	}
}

func TestCaptureCancel(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("a")
	h.typeText("Never saved")
	h.do("esc")
	if h.m.overlay != "" || count(t, h) != len(fixture) {
		t.Errorf("overlay %q, %d tasks", h.m.overlay, count(t, h))
	}
}

// --- 6.2: filter ---

func TestFilterCombinedQuery(t *testing.T) {
	h := newHarness(t, 150, 45, Options{}, append(append([]seed{}, fixture...),
		seed{title: "Origin check closed", status: task.StatusDone, priority: task.PriorityHigh, tags: []string{"webui"}},
		seed{title: "Origin of the low one", status: task.StatusNew, priority: task.PriorityLow, tags: []string{"webui"}},
		seed{title: "Origin without the tag", status: task.StatusTodo, priority: task.PriorityHigh},
	)...)
	h.press("/")
	h.typeText(">open #webui !high origin")
	if got := ids(h); !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("shown %v, want [3]", got)
	}
	if !strings.Contains(h.screen(), "1 of 10") {
		t.Error("no 1 of 10 count")
	}
	if !strings.Contains(h.m.render(), sMatch.Render("Origin")) {
		t.Error("the match is not highlighted")
	}
	h.press("enter")
	if h.m.overlay != "" || len(ids(h)) != 1 {
		t.Error("enter did not keep the filter")
	}
	// Shared with the board.
	h.press("tab")
	for i := range task.Statuses {
		for _, tk := range h.m.column(i) {
			if tk.ID != "t0003" {
				t.Errorf("board shows #%v under the filter", tk.ID)
			}
		}
	}
	h.press("tab")
	// / then esc clears.
	h.press("/", "esc")
	if len(ids(h)) != 10 || h.m.query != "" {
		t.Errorf("esc did not clear: %v", ids(h))
	}
}

func TestFilterNextMatch(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("/")
	h.typeText("#webui")
	h.press("enter")
	if h.selected() != 3 {
		t.Fatalf("selected #%d", h.selected())
	}
	for _, step := range []struct {
		key string
		id  int
	}{{"n", 2}, {"n", 3}, {"N", 2}} {
		h.press(step.key)
		if h.selected() != step.id {
			t.Errorf("%s: #%d, want #%d", step.key, h.selected(), step.id)
		}
	}
}

func TestStartWithBoardAndFilter(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board", Filter: "!high"})
	if h.m.view != modeBoard {
		t.Fatal("not on the board")
	}
	var shown []int
	for i := range task.Statuses {
		for _, tk := range h.m.column(i) {
			shown = append(shown, num(tk.ID))
		}
	}
	if !reflect.DeepEqual(shown, []int{3, 1}) {
		t.Errorf("board shows %v, want [3 1]", shown)
	}
}

// --- 6.3: saved views ---

type fileState struct {
	size int64
	mod  time.Time
}

func tree(t *testing.T, dir string) map[string]fileState {
	t.Helper()
	out := map[string]fileState{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Directories count by their presence only: NTFS updates a fresh
		// directory's mtime late, with nothing written into it.
		if d.IsDir() {
			out[p] = fileState{}
			return nil
		}
		info, _ := d.Info()
		out[p] = fileState{info.Size(), info.ModTime()}
		return nil
	})
	return out
}

func TestSavedViews(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	before := tree(t, h.st.Project)

	h.press("/")
	h.typeText(">new")
	h.press("ctrl+s")
	if h.m.overlay != modeSaveView {
		t.Fatal("ctrl+s did not ask for a name")
	}
	h.typeText("triage")
	h.press("enter")
	if _, err := os.Stat(filepath.Join(h.config, "backlog", "views.yaml")); err != nil {
		t.Fatalf("views.yaml not in the config dir: %v", err)
	}
	if after := tree(t, h.st.Project); !reflect.DeepEqual(before, after) {
		t.Error("saving a view changed the project directory")
	}

	h.press("/", "esc")
	if h.m.query != "" {
		t.Fatal("filter not cleared")
	}
	h.press("v", "1")
	if h.m.query != ">new" || !reflect.DeepEqual(ids(h), []int{3, 2}) {
		t.Errorf("v1: query %q shown %v", h.m.query, ids(h))
	}

	// A fresh TUI with the same config dir has the view.
	h2 := openHarness(t, h.st, 150, 45, Options{ConfigDir: h.config})
	h2.press("v", "1")
	if h2.m.query != ">new" {
		t.Errorf("view not kept between runs: %q", h2.m.query)
	}
}

// --- 7.1: live reload ---

func tick(h *harness) { h.m.Update(tickMsg(clock)) }

func TestLiveReload(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	nt, err := ops.Add(h.st, io.Discard, ops.AddRequest{Title: "New finding"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2 && h.m.find(nt.ID) == nil; i++ {
		tick(h)
	}
	if h.m.find(nt.ID) == nil || !strings.Contains(h.screen(), "New finding") {
		t.Fatal("the task added outside did not appear within two ticks")
	}
	if !strings.Contains(h.toastsText(), "#t0008 added outside the TUI") {
		t.Errorf("toast %q", h.toastsText())
	}

	// A change outside is picked up too.
	if _, err := ops.SetStatus(h.st, io.Discard, "t0002", task.StatusDoing); err != nil {
		t.Fatal(err)
	}
	tick(h)
	if tk := h.m.find("t0002"); tk == nil || tk.Status != task.StatusDoing {
		t.Error("status changed outside not picked up")
	}
}

func TestSelectedTaskDeletedOutside(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(1) // list order 3, 2, 1, 7, …
	if _, err := ops.Remove(h.st, io.Discard, "t0001"); err != nil {
		t.Fatal(err)
	}
	tick(h)
	if h.m.find("t0001") != nil {
		t.Fatal("deleted task still loaded")
	}
	if h.selected() != 7 {
		t.Errorf("selection moved to #%d, want the neighbour #7", h.selected())
	}
}

func TestSelectionKeptAcrossReload(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(4)
	if _, err := ops.Add(h.st, io.Discard, ops.AddRequest{Title: "Something urgent", Priority: task.PriorityHigh}); err != nil {
		t.Fatal(err)
	}
	tick(h)
	if h.selected() != 4 {
		t.Errorf("selection moved to #%d", h.selected())
	}
}
