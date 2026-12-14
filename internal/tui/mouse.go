package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/task"
)

// The mouse is resolved through a hit map that render records as it draws:
// every list row, card, board column, sidebar entry and picker option notes
// the cells it occupies. The layout code is therefore the one place that
// knows where things are, and a click lands on whatever was drawn under it.
// Every mouse action has a key as well; --no-mouse leaves the mouse to the
// terminal.

type hitKind int

const (
	hitList    hitKind = iota + 1 // the list pane: the wheel moves the selection
	hitRow                        // a task row in the list or a card on the board
	hitGroup                      // a status heading in the list, a drop target
	hitColumn                     // a board column, the drop target of a drag
	hitSidebar                    // a status in the sidebar, a drop target too
	hitPick                       // an option in the status or priority picker
)

// bodyTop is the screen row the body starts on, below the header.
const bodyTop = 1

// doubleClick is how close two clicks on the same task must be to open it.
const doubleClick = 400 * time.Millisecond

type hit struct {
	x, y, w, h int
	kind       hitKind
	id         string // hitRow
	col        int    // hitColumn, and hitRow on the board
	status     string // hitSidebar ("" is every status), hitGroup and hitRow in the list
	act        action // hitPick
}

func (h hit) contains(x, y int) bool {
	return x >= h.x && x < h.x+h.w && y >= h.y && y < h.y+h.h
}

// mark records a region of the screen being drawn.
func (m *Model) mark(h hit) {
	if h.w > 0 && h.h > 0 {
		m.hits = append(m.hits, h)
	}
}

// hitAt is what was drawn last at (x, y) among kinds: a card is recorded
// after its column, so it wins over it.
func (m *Model) hitAt(x, y int, kinds ...hitKind) (hit, bool) {
	for i := len(m.hits) - 1; i >= 0; i-- {
		h := m.hits[i]
		if !h.contains(x, y) {
			continue
		}
		for _, k := range kinds {
			if h.kind == k {
				return h, true
			}
		}
	}
	return hit{}, false
}

// dragState is a card held down on the board, or a row held down in the
// list.
type dragState struct {
	id   string
	from string // the status it was picked up in
	over string // the status under the pointer, "" outside every drop target
}

// dropping reports whether status s is where the held task would land.
func (m *Model) dropping(s string) bool {
	return m.drag != nil && s != "" && m.drag.over == s && s != m.drag.from
}

// dropTarget is the status a task let go of at (x, y) would move to, ""
// when nothing there takes a drop. On the board that is the column under the
// pointer; in the list it is the status group of the row or heading under
// it, or a status in the sidebar.
func (m *Model) dropTarget(x, y int) string {
	if m.view == modeBoard {
		if h, ok := m.hitAt(x, y, hitColumn); ok {
			return task.Statuses[h.col]
		}
		return ""
	}
	if h, ok := m.hitAt(x, y, hitRow, hitGroup, hitSidebar); ok {
		return h.status
	}
	return ""
}

type clickState struct {
	id string
	at time.Time
}

func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	if m.opts.NoMouse {
		return nil
	}
	ms := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		if ms.Button == tea.MouseLeft {
			return m.click(ms.X, ms.Y)
		}
	case tea.MouseMotionMsg:
		m.dragTo(ms.X, ms.Y)
	case tea.MouseReleaseMsg:
		return m.drop(ms.X, ms.Y)
	case tea.MouseWheelMsg:
		m.wheel(ms.X, ms.Y, ms.Button)
	}
	return nil
}

func (m *Model) click(x, y int) tea.Cmd {
	m.drag = nil
	switch m.overlay {
	case "":
	case modeStatus, modePriority:
		h, ok := m.hitAt(x, y, hitPick)
		if !ok {
			return nil
		}
		if m.overlay == modeStatus {
			return m.statusAction(h.act)
		}
		return m.priorityAction(h.act)
	default:
		return nil
	}
	if m.detail {
		return nil
	}
	h, ok := m.hitAt(x, y, hitRow, hitSidebar, hitColumn)
	if !ok {
		return nil
	}
	switch h.kind {
	case hitSidebar:
		m.sideStatus = h.status
		m.ensureSelection()
	case hitColumn:
		m.moveColumn(h.col - m.boardCol)
	case hitRow:
		double := m.lastClick.id == h.id && m.now().Sub(m.lastClick.at) < doubleClick
		m.lastClick = clickState{id: h.id, at: m.now()}
		m.selID = h.id
		m.ensureSelection()
		if double {
			m.lastClick = clickState{}
			m.detail, m.detailScroll = true, 0
			return nil
		}
		if t := m.find(h.id); t != nil {
			m.drag = &dragState{id: h.id, from: t.Status, over: t.Status}
		}
	}
	return nil
}

// dragTo follows the pointer while a task is held, for the drop highlight.
func (m *Model) dragTo(x, y int) {
	if m.drag == nil {
		return
	}
	m.drag.over = m.dropTarget(x, y)
}

// drop lets go of a held task: over another status it is the same status
// change as choosing that status in the picker, decline dialog and blocked
// refusal included; anywhere else it changes nothing.
func (m *Model) drop(x, y int) tea.Cmd {
	d := m.drag
	m.drag = nil
	if d == nil {
		return nil
	}
	to := m.dropTarget(x, y)
	if to == "" || to == d.from {
		return nil
	}
	t := m.find(d.id)
	if t == nil {
		return nil
	}
	return m.setStatus(t, to)
}

// wheel scrolls the pane under the pointer: the help or the detail when
// they are open, otherwise the list or the board column it is over.
func (m *Model) wheel(x, y int, b tea.MouseButton) {
	d := 0
	switch b {
	case tea.MouseWheelDown:
		d = 1
	case tea.MouseWheelUp:
		d = -1
	default:
		return
	}
	switch {
	case m.overlay == modeHelp:
		m.helpScroll = max(m.helpScroll+3*d, 0)
		return
	case m.overlay != "":
		return
	case m.detail:
		m.detailScroll = max(m.detailScroll+3*d, 0)
		return
	}
	h, ok := m.hitAt(x, y, hitList, hitColumn)
	if !ok {
		return
	}
	if h.kind == hitColumn && h.col != m.boardCol {
		m.moveColumn(h.col - m.boardCol)
	}
	m.move(d)
}
