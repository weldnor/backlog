package tui

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/weldnor/backlog/internal/task"
)

// mouse renders the screen (so the hit map is what a person would be looking
// at), sends msg, and runs whatever change it starts.
func (h *harness) mouse(msg tea.Msg) {
	h.t.Helper()
	h.m.render()
	_, cmd := h.m.Update(msg)
	h.run(cmd)
}

func (h *harness) click(x, y int) {
	h.t.Helper()
	h.mouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) wheel(x, y int, b tea.MouseButton) {
	h.t.Helper()
	h.mouse(tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

// drag holds the left button down at from, moves to to and, when release is
// set, lets go there.
func (h *harness) drag(from, to [2]int, release bool) {
	h.t.Helper()
	h.click(from[0], from[1])
	h.mouse(tea.MouseMotionMsg{X: to[0], Y: to[1], Button: tea.MouseLeft})
	if release {
		h.mouse(tea.MouseReleaseMsg{X: to[0], Y: to[1], Button: tea.MouseLeft})
	}
}

// locate is the screen cell where text first appears at or below row from.
func (h *harness) locate(text string, from ...int) [2]int {
	h.t.Helper()
	start := 0
	if len(from) > 0 {
		start = from[0]
	}
	for y, line := range strings.Split(h.screen(), "\n") {
		if y < start {
			continue
		}
		if i := strings.Index(line, text); i >= 0 {
			return [2]int{width(line[:i]), y}
		}
	}
	h.t.Fatalf("%q is not on the screen:\n%s", text, h.screen())
	return [2]int{}
}

// column is a point inside the board column whose heading is status, well
// below its cards.
func (h *harness) column(status string) [2]int {
	h.t.Helper()
	p := h.locate(" "+status, bodyTop)
	return [2]int{p[0] + 2, h.m.h - 4}
}

func folder(t *task.Task) string { return filepath.Base(filepath.Dir(t.Path)) }

func TestMouseModeSequence(t *testing.T) {
	const cellMotion = "\x1b[?1002h"
	h := newHarness(t, 120, 40, Options{})
	_, out := runProgram(t, h.m, 120, 40, nil)
	if !bytes.Contains(out, []byte(cellMotion)) {
		t.Errorf("mouse cell-motion mode not enabled by default")
	}
	h = newHarness(t, 120, 40, Options{NoMouse: true})
	_, out = runProgram(t, h.m, 120, 40, nil)
	for _, mode := range []string{"?1000h", "?1002h", "?1003h", "?1006h"} {
		if bytes.Contains(out, []byte(mode)) {
			t.Errorf("--no-mouse still emits %q", mode)
		}
	}
}

// Every task row and card on the screen resolves, through the hit map, to the
// task drawn there.
func TestHitMapResolvesEveryTask(t *testing.T) {
	cardID := regexp.MustCompile(`#t(\d{4})\b`)
	for _, size := range [][2]int{{150, 45}, {80, 24}} {
		for _, view := range []string{"list", "board"} {
			t.Run(view+"/"+strconv.Itoa(size[0]), func(t *testing.T) {
				h := newHarness(t, size[0], size[1], Options{View: view})
				h.m.render()
				lines := strings.Split(h.screen(), "\n")
				seen := map[int]bool{}
				check := func(id, x, y int) {
					t.Helper()
					got, ok := h.m.hitAt(x, y, hitRow)
					if !ok || got.id != tid(id) {
						t.Errorf("cell (%d,%d) shows #%d but resolves to %+v (found %v)", x, y, id, got, ok)
					}
					seen[id] = true
				}
				for y, line := range lines[bodyTop : len(lines)-1] {
					y += bodyTop
					if view == "list" {
						for i, s := range fixture {
							prefix := s.title[:12]
							if j := strings.Index(line, prefix); j >= 0 {
								check(i+1, width(line[:j]), y)
							}
						}
						continue
					}
					for _, mt := range cardID.FindAllStringSubmatchIndex(line, -1) {
						id, _ := strconv.Atoi(line[mt[2]:mt[3]])
						check(id, width(line[:mt[0]]), y)
					}
				}
				want := len(fixture)
				if view == "board" && h.m.folded() {
					want -= 2 // done and declined are folded to their headings
				}
				if len(seen) != want {
					t.Errorf("found %d tasks on screen, want %d:\n%s", len(seen), want, h.screen())
				}
			})
		}
	}
}

func TestClickSelectsAndDoubleClickOpens(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	p := h.locate("Origin header")
	h.click(p[0], p[1])
	if h.selected() != 3 || h.m.detail {
		t.Fatalf("selected #%d, detail %v; want #3 in the list", h.selected(), h.m.detail)
	}
	if !strings.Contains(h.screen(), "The web UI accepts a PATCH") {
		t.Errorf("preview does not show #3:\n%s", h.screen())
	}
	h.click(p[0], p[1])
	if !h.m.detail || h.selected() != 3 {
		t.Errorf("double-click did not open #3: detail %v, selected #%d", h.m.detail, h.selected())
	}
}

func TestClickOnBoardCard(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	p := h.locate("#t0004")
	h.click(p[0], p[1])
	if h.selected() != 4 || h.m.boardCol != statusRank(task.StatusDoing) {
		t.Errorf("selected #%d in column %d; want #4 in doing", h.selected(), h.m.boardCol)
	}
	h.mouse(tea.MouseReleaseMsg{X: p[0], Y: p[1], Button: tea.MouseLeft})
	if got := h.find(4).Status; got != task.StatusDoing {
		t.Errorf("a click moved the card to %s", got)
	}
}

func TestClickSidebarStatus(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	p := h.locate(" doing", bodyTop)
	h.click(p[0]+2, p[1])
	if h.m.sideStatus != task.StatusDoing || h.selected() != 4 {
		t.Fatalf("sidebar %q, selected #%d; want doing and #4", h.m.sideStatus, h.selected())
	}
	p = h.locate(" all", bodyTop)
	h.click(p[0]+2, p[1])
	if h.m.sideStatus != "" {
		t.Errorf("clicking all left the sidebar on %q", h.m.sideStatus)
	}
}

func TestClickPickerOptions(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.selectTask(1)
	h.press("s")
	p := h.locate("3  ", h.locate("Set status")[1])
	h.click(p[0]+4, p[1])
	tk := h.find(1)
	if tk.Status != task.StatusDoing || folder(tk) != task.StatusDoing {
		t.Fatalf("status %s in %s; want doing", tk.Status, folder(tk))
	}
	if h.m.overlay != "" || !strings.Contains(h.toastsText(), "#t0001") {
		t.Errorf("overlay %q, toasts %q", h.m.overlay, h.toastsText())
	}

	h.press("p")
	p = h.locate("l  ", h.locate("Set priority")[1])
	h.click(p[0]+4, p[1])
	if tk := h.find(1); tk.Priority != task.PriorityLow || tk.Status != task.StatusDoing {
		t.Errorf("priority %s status %s; want low and doing", tk.Priority, tk.Status)
	}

	// A click outside the options leaves the picker open and changes nothing.
	h.press("s")
	h.click(0, 0)
	if h.m.overlay != modeStatus || h.find(1).Status != task.StatusDoing {
		t.Errorf("overlay %q, status %s", h.m.overlay, h.find(1).Status)
	}
}

func TestWheelScrollsThePaneUnderThePointer(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	first := h.selected()
	p := h.locate("Origin header")
	h.wheel(p[0], p[1], tea.MouseWheelDown)
	if h.selected() == first {
		t.Errorf("wheel over the list did not move the selection")
	}
	h.wheel(p[0], p[1], tea.MouseWheelUp)
	if h.selected() != first {
		t.Errorf("wheel up did not move back: #%d, want #%d", h.selected(), first)
	}

	// Over the preview pane nothing in the list moves.
	q := h.locate("assignee")
	h.wheel(q[0], q[1], tea.MouseWheelDown)
	if h.selected() != first {
		t.Errorf("wheel over the preview moved the list to #%d", h.selected())
	}

	b := newHarness(t, 150, 45, Options{View: "board"})
	col := b.column(task.StatusNew)
	b.wheel(col[0], col[1], tea.MouseWheelDown)
	if b.m.boardCol != statusRank(task.StatusNew) {
		t.Errorf("wheel over the new column left column %d active", b.m.boardCol)
	}

	d := newHarness(t, 80, 24, Options{ID: "t0001"})
	d.wheel(10, 10, tea.MouseWheelDown)
	if d.m.detailScroll == 0 {
		t.Errorf("wheel did not scroll the detail")
	}
	d.press("esc", "?")
	d.wheel(10, 10, tea.MouseWheelDown)
	if d.m.helpScroll == 0 {
		t.Errorf("wheel did not scroll the help")
	}
}

func TestDragCardToColumn(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	h.drag(h.locate("#t0001"), h.column(task.StatusDone), true)
	tk := h.find(1)
	if tk.Status != task.StatusDone || folder(tk) != task.StatusDone {
		t.Errorf("status %s in %s; want done", tk.Status, folder(tk))
	}
	if h.m.drag != nil {
		t.Errorf("drag still held after the drop")
	}
}

func TestDragIntoDeclinedAsksForReason(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	h.drag(h.locate("#t0002"), h.column(task.StatusDeclined), true)
	if h.m.overlay != modeDecline || h.find(2).Status != task.StatusNew {
		t.Fatalf("overlay %q, status %s; want the decline dialog and new", h.m.overlay, h.find(2).Status)
	}
	h.do("enter")
	if h.find(2).Status != task.StatusNew {
		t.Fatalf("declined with an empty reason")
	}
	h.typeText("duplicate of #3")
	h.do("enter")
	tk := h.find(2)
	if tk.Status != task.StatusDeclined || tk.Reason != "duplicate of #3" {
		t.Errorf("status %s reason %q", tk.Status, tk.Reason)
	}
}

func TestDragBlockedOntoDoneIsRefused(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	h.drag(h.locate("#t0007"), h.column(task.StatusDone), true)
	if h.m.overlay != modeBlocked || h.find(7).Status != task.StatusTodo {
		t.Errorf("overlay %q, status %s; want the blocked dialog and todo", h.m.overlay, h.find(7).Status)
	}
	if !strings.Contains(h.screen(), "cannot be marked done") {
		t.Errorf("refusal not shown:\n%s", h.screen())
	}
}

func TestDragCancelled(t *testing.T) {
	t.Run("released outside every column", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{View: "board"})
		h.drag(h.locate("#t0001"), [2]int{10, 0}, true)
		if got := h.find(1).Status; got != task.StatusTodo {
			t.Errorf("status %s, want todo", got)
		}
	})
	t.Run("esc during the drag", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{View: "board"})
		done := h.column(task.StatusDone)
		h.drag(h.locate("#t0001"), done, false)
		h.press("esc")
		h.mouse(tea.MouseReleaseMsg{X: done[0], Y: done[1], Button: tea.MouseLeft})
		if got := h.find(1).Status; got != task.StatusTodo {
			t.Errorf("status %s, want todo", got)
		}
	})
}

// The column a held card would land in is marked, in words as well as colour.
func TestDragSnapshot(t *testing.T) {
	h := newHarness(t, 150, 45, Options{View: "board"})
	h.drag(h.locate("#t0001"), h.column(task.StatusDone), false)
	s := h.screen()
	if !strings.Contains(s, "drop: set done") {
		t.Errorf("target column not marked:\n%s", s)
	}
	golden.RequireEqual(t, s)
}

// In the list a row can be dropped on any row or heading of another status
// group, or on a status in the sidebar.
func TestDragListRow(t *testing.T) {
	cases := []struct {
		name   string
		target func(h *harness) [2]int
		want   string
	}{
		{"onto a row of another group", func(h *harness) [2]int { return h.locate("Watcher misses") }, task.StatusTodo},
		{"onto a group heading", func(h *harness) [2]int { return h.locate("DOING") }, task.StatusDoing},
		{"onto a sidebar status", func(h *harness) [2]int { return h.locate(" done ", bodyTop) }, task.StatusDone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, 150, 45, Options{})
			h.drag(h.locate("Filter drops"), c.target(h), true)
			tk := h.find(2)
			if tk.Status != c.want || folder(tk) != c.want {
				t.Errorf("status %s in %s; want %s", tk.Status, folder(tk), c.want)
			}
			if h.m.drag != nil {
				t.Errorf("drag still held after the drop")
			}
		})
	}
}

func TestDragListRowWithinItsGroup(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.drag(h.locate("Filter drops"), h.locate("Origin header"), true)
	if got := h.find(2).Status; got != task.StatusNew {
		t.Errorf("status %s, want new", got)
	}
	if h.m.overlay != "" {
		t.Errorf("overlay %q opened", h.m.overlay)
	}
}

func TestDragListRowIntoDeclinedAndBlocked(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.drag(h.locate("Filter drops"), h.locate("DECLINED"), true)
	if h.m.overlay != modeDecline || h.find(2).Status != task.StatusNew {
		t.Fatalf("overlay %q, status %s; want the decline dialog and new", h.m.overlay, h.find(2).Status)
	}

	b := newHarness(t, 150, 45, Options{})
	b.drag(b.locate("Release notes"), b.locate("DONE"), true)
	if b.m.overlay != modeBlocked || b.find(7).Status != task.StatusTodo {
		t.Errorf("overlay %q, status %s; want the blocked dialog and todo", b.m.overlay, b.find(7).Status)
	}
}

func TestDragListRowCancelled(t *testing.T) {
	t.Run("released on the preview", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{})
		h.drag(h.locate("Filter drops"), [2]int{140, 30}, true)
		if got := h.find(2).Status; got != task.StatusNew {
			t.Errorf("status %s, want new", got)
		}
	})
	t.Run("esc during the drag", func(t *testing.T) {
		h := newHarness(t, 150, 45, Options{})
		done := h.locate("DONE")
		h.drag(h.locate("Filter drops"), done, false)
		h.press("esc")
		h.mouse(tea.MouseReleaseMsg{X: done[0], Y: done[1], Button: tea.MouseLeft})
		if got := h.find(2).Status; got != task.StatusNew {
			t.Errorf("status %s, want new", got)
		}
	})
}

// The group and the sidebar status a held row would land in are marked.
func TestDragListRowHighlight(t *testing.T) {
	h := newHarness(t, 150, 45, Options{})
	h.drag(h.locate("Filter drops"), h.locate("Watcher misses"), false)
	if s := h.screen(); !strings.Contains(s, "drop: set todo") {
		t.Errorf("target group not marked:\n%s", s)
	}
	h.mouse(tea.MouseMotionMsg{X: 140, Y: 30, Button: tea.MouseLeft})
	if s := h.screen(); strings.Contains(s, "drop: set") {
		t.Errorf("a target is still marked off every target:\n%s", s)
	}
}

// With --no-mouse, mouse messages change nothing.
func TestNoMouseIgnoresTheMouse(t *testing.T) {
	h := newHarness(t, 150, 45, Options{NoMouse: true})
	first := h.selected()
	p := h.locate("Origin header")
	h.click(p[0], p[1])
	h.wheel(p[0], p[1], tea.MouseWheelDown)
	if h.selected() != first {
		t.Errorf("selection moved to #%d", h.selected())
	}
}
