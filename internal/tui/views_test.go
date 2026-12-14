package tui

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func ids(h *harness) []int {
	var out []int
	for _, t := range h.m.listed() {
		out = append(out, num(t.ID))
	}
	return out
}

// The list is grouped new, todo, doing, done, declined, and each group is in
// `backlog list` order: priority descending, then id.
func TestListOrder(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	if got, want := ids(h), []int{3, 2, 1, 7, 4, 6, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("list order %v, want %v", got, want)
	}
	s := h.screen()
	last := -1
	for _, head := range []string{"NEW 2", "TODO 2", "DOING 1", "DONE 1", "DECLINED 1"} {
		i := strings.Index(s, head)
		if i < 0 || i < last {
			t.Errorf("group heading %q missing or out of order", head)
		}
		last = i
	}
}

func TestListMovesAcrossGroups(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	want := []int{3, 2, 1, 7, 4, 6, 5}
	for i, id := range want {
		if h.selected() != id {
			t.Fatalf("after %d j: selected #%d, want #%d", i, h.selected(), id)
		}
		if !strings.Contains(h.screen(), "│ #"+tid(id)+" ") {
			t.Errorf("preview does not show #%d", id)
		}
		h.press("j")
	}
	if h.selected() != 5 {
		t.Errorf("j past the end moved to #%d", h.selected())
	}
	h.press("k", "k")
	if h.selected() != 4 {
		t.Errorf("k across done back into doing: #%d, want #4", h.selected())
	}
	h.press("g")
	if h.selected() != 3 {
		t.Errorf("g: #%d, want #3", h.selected())
	}
	h.press("G")
	if h.selected() != 5 {
		t.Errorf("G: #%d, want #5", h.selected())
	}
}

func TestSidebarNarrowsByStatus(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("]", "]") // all → new → todo
	if got, want := ids(h), []int{1, 7}; !reflect.DeepEqual(got, want) {
		t.Errorf("narrowed to todo: %v, want %v", got, want)
	}
	if !strings.Contains(h.screen(), "2 of 7") {
		t.Error("count does not say 2 of 7")
	}
	h.press("[", "[")
	if len(ids(h)) != 7 {
		t.Errorf("back to all: %v", ids(h))
	}
}

func TestSidebarCounts(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	s := h.screen()
	for _, want := range []string{"◌ new              2", "◐ doing            1", "▲ high             2", "▽ low              2", "#webui             2", "open 5"} {
		if !strings.Contains(s, want) {
			t.Errorf("sidebar lacks %q", want)
		}
	}
}

// The preview of a declined task carries its reason, and the list snapshot
// shows a declined task selected.
func TestListView(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	snapshot(t, h, 150, 45, "G")
	s := h.screen()
	for _, want := range []string{"#t0005 · ⊘ declined · ▽ low", "reason ›  Superseded by the rewrite in #4.", "created   2026-12-07 12:00 · agent"} {
		if !strings.Contains(s, want) {
			t.Errorf("preview lacks %q", want)
		}
	}
}

func TestPreviewFields(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(1)
	s := h.screen()
	for _, want := range []string{
		"#t0001 · ○ todo · ▲ high", "Watcher misses renames on Windows", "tags      #tui #store", "assignee  anton",
		"source    main @ 4f2a9c1", "files     internal/store/store.go", "Renaming a task file in Explorer",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("preview of #1 lacks %q", want)
		}
	}
	h.selectTask(7)
	if !strings.Contains(h.screen(), "links     blocked-by → #t0004") {
		t.Error("preview of #7 lacks its link")
	}
}

// Below 100 columns Enter opens the task full-screen; esc goes back.
func TestDetail(t *testing.T) {
	h := newHarness(t, 80, 24, Options{})
	h.selectTask(1)
	h.press("enter")
	if !h.m.detail {
		t.Fatal("enter did not open the detail")
	}
	s := h.screen()
	if !strings.Contains(s, "assignee  anton") || strings.Contains(s, "ID P TITLE") {
		t.Errorf("detail is not full-screen:\n%s", s)
	}
	if !strings.Contains(s, "DETAIL") {
		t.Error("key bar does not show the detail mode")
	}
	h.press("esc")
	if h.m.detail || h.selected() != 1 {
		t.Errorf("esc: detail %v, selected #%d", h.m.detail, h.selected())
	}
}

// Esc quits from the list and the board, as q does.
func TestEscQuits(t *testing.T) {
	for _, view := range []string{"list", "board"} {
		h := newHarness(t, 150, 45, Options{View: view})
		_, cmd := h.m.Update(keyMsg("esc"))
		if cmd == nil {
			t.Fatalf("%s: esc returned no command", view)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: esc did not quit", view)
		}
	}
}

// `backlog tui 1` opens with #1 selected and its detail shown.
func TestDetailSnapshot(t *testing.T) {
	h := newHarness(t, 80, 24, Options{ID: "t0001"})
	snapshot(t, h, 80, 24)
	if !h.m.detail || h.selected() != 1 {
		t.Errorf("detail %v, selected #%d", h.m.detail, h.selected())
	}
}

func TestOpenWithIDOnBoard(t *testing.T) {
	h := newHarness(t, 150, 45, Options{ID: "t0004", View: "board"})
	if !h.m.detail || h.selected() != 4 {
		t.Errorf("detail %v, selected #%d", h.m.detail, h.selected())
	}
}

func TestBoard(t *testing.T) {
	t.Run("150", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{View: "board"})
		snapshot(t, h, 150, 45)
		s := h.screen()
		if !strings.Contains(s, "Add a version command") || !strings.Contains(s, "Flaky end-to-end") {
			t.Error("done and declined are folded at 150 columns")
		}
	})
	t.Run("80", func(t *testing.T) {
		h := newHarness(t, 80, 24, Options{View: "board"})
		snapshot(t, h, 80, 24)
		s := h.screen()
		if strings.Contains(s, "Add a version command") || !strings.Contains(s, "z to unfold") {
			t.Errorf("done and declined are not folded at 80 columns:\n%s", s)
		}
		if !regexp.MustCompile(`● done +1 │ ⊘ declined 1`).MatchString(s) {
			t.Error("folded columns lost their headings and counts")
		}
	})
}

func TestBoardFold(t *testing.T) {
	h := newHarness(t, 80, 24, Options{View: "board"})
	h.press("z")
	if s := h.screen(); !strings.Contains(s, "#t0006") || strings.Contains(s, "z to unfold") {
		t.Error("z did not unfold at 80 columns")
	}
	h = newHarness(t, 150, 45, Options{View: "board"})
	h.press("z")
	if strings.Contains(h.screen(), "Add a version command") {
		t.Error("z did not fold at 150 columns")
	}
}

func TestBoardNavigation(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.press("tab")
	if h.m.view != modeBoard || !strings.Contains(h.screen(), "view board") {
		t.Fatal("tab did not switch to the board")
	}
	if h.selected() != 3 || h.m.boardCol != 0 {
		t.Fatalf("board starts at #%d in column %d", h.selected(), h.m.boardCol)
	}
	steps := []struct {
		key string
		id  int
		col int
	}{
		{"j", 2, 0}, {"l", 7, 1}, {"k", 1, 1}, {"l", 4, 2}, {"l", 6, 3}, {"l", 5, 4}, {"l", 5, 4}, {"h", 6, 3}, {"h", 4, 2},
	}
	for _, s := range steps {
		h.press(s.key)
		if h.selected() != s.id || h.m.boardCol != s.col {
			t.Fatalf("%s: #%d in column %d, want #%d in column %d", s.key, h.selected(), h.m.boardCol, s.id, s.col)
		}
	}
	h.press("tab")
	if h.m.view != modeList || h.selected() != 4 {
		t.Errorf("tab back: view %s, #%d", h.m.view, h.selected())
	}
}
