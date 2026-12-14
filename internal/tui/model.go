// Package tui is `backlog tui`: a full-screen, keyboard-first terminal UI onto
// the same store the CLI and the web UI use.
//
// Every change goes through internal/ops, inside a tea.Cmd with a buffer of
// its own as the diagnostics writer, so hooks never write onto the screen and
// never block navigation. The model never hands ops a task it holds: ops
// re-reads the task by identifier before writing, which is what keeps an
// edit made outside the TUI since it last looked from being overwritten.
package tui

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
	"github.com/weldnor/backlog/internal/tokens"
)

// Options is how `backlog tui` was started.
type Options struct {
	// View is "list" (the default) or "board".
	View string
	// Filter is a filter query to start with.
	Filter string
	// ASCII draws statuses and priorities with ASCII characters only.
	ASCII bool
	// NoMouse leaves the mouse to the terminal, so its own text selection
	// works; every mouse action also has a key.
	NoMouse bool
	// ID, when non-zero, opens with that task selected and its detail shown.
	ID string
	// Version is the running binary's version, for validate's skill check.
	Version string

	// ConfigDir is where saved views are kept, under backlog/views.yaml.
	// Empty means os.UserConfigDir().
	ConfigDir string
	// Editor overrides $VISUAL and $EDITOR.
	Editor string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// NoTick leaves the one-second tick to the caller (tests send tickMsg).
	NoTick bool
	// Exec runs an interactive process with the terminal handed over to it;
	// nil means tea.ExecProcess.
	Exec func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	// Open opens a file with the platform's default application; nil means
	// the platform opener.
	Open func(path string) error
}

// Layout breakpoints, in terminal cells.
const (
	minWidth, minHeight = 80, 24
	wideWidth           = 140 // sidebar, list and preview
	mediumWidth         = 100 // list and preview
	boardWideWidth      = 120 // below this the board folds done and declined
	toastLife           = 4 * time.Second
	errorToastLife      = 8 * time.Second
)

// Model is the root Bubble Tea model.
type Model struct {
	st      *store.Store
	opts    Options
	g       glyphs
	project string
	branch  string

	all   []*task.Task
	known map[string]bool
	fp    fingerprint

	view          mode // modeList or modeBoard
	detail        bool
	detailScroll  int
	selID         string
	selIdx        int
	boardCol      int
	listOffset    int
	sidebarToggle bool
	sideStatus    string // "" for every status
	foldToggle    bool
	sortByAge     bool

	query string
	q     tokens.Query

	overlay mode // "" when no dialog is open
	input   textinput.Model
	inputOp string // rename, tags, assign, link
	inputID string

	declineID  string
	blocked    *blockedState
	confirmID  string
	cap        *captureState
	editErr    *editState
	views      []savedView
	pending    int
	validating bool
	helpScroll int

	hits      []hit // where render drew what, for the mouse
	drag      *dragState
	lastClick clickState

	toasts []toast
	w, h   int
}

type toastKind int

const (
	toastOK toastKind = iota
	toastErr
	toastInfo
	toastWarn
)

type toast struct {
	text  string
	kind  toastKind
	until time.Time
}

type tickMsg time.Time

// New builds the model for st. It reads the backlog once; the tick keeps it
// current from then on.
func New(st *store.Store, opts Options) (*Model, error) {
	m := &Model{
		st:      st,
		opts:    opts,
		g:       defaultGlyphs,
		project: filepath.Base(st.Project),
		branch:  store.Provenance(st.Project).Branch,
		view:    modeList,
		known:   map[string]bool{},
		selIdx:  0,
	}
	if opts.ASCII {
		m.g = asciiGlyphs
	}
	if opts.View == "board" {
		m.view = modeBoard
	}
	if err := m.load(false); err != nil {
		return nil, err
	}
	m.views, _ = loadViews(m.configDir())
	if opts.Filter != "" {
		m.setQuery(opts.Filter)
	}
	if opts.ID != "" {
		m.selID = opts.ID
		m.detail = true
		if m.view == modeBoard {
			m.view = modeList
		}
	}
	m.ensureSelection()
	return m, nil
}

func (m *Model) now() time.Time {
	if m.opts.Now != nil {
		return m.opts.Now()
	}
	return time.Now()
}

// Init starts the clock that drives live reload and toast expiry.
func (m *Model) Init() tea.Cmd {
	return m.tick()
}

func (m *Model) tick() tea.Cmd {
	if m.opts.NoTick {
		return nil
	}
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		m.expireToasts()
		m.checkDisk()
		return m, m.tick()
	case opDoneMsg:
		return m, m.opDone(msg)
	case validateMsg:
		m.validateDone(msg)
		return m, nil
	case editorDoneMsg:
		return m, m.editorDone(msg)
	case captureEditorMsg:
		m.captureEditorDone(msg)
		return m, nil
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.MouseMsg:
		return m, m.mouse(msg)
	case tea.PasteMsg:
		return m, m.forwardToInput(msg)
	}
	return m, m.forwardToInput(msg)
}

// mode is the mode keys are read in now.
func (m *Model) mode() mode {
	if m.overlay != "" {
		return m.overlay
	}
	if m.detail {
		return modeDetail
	}
	return m.view
}

// textMode reports whether keys the keymap does not bind are typed into an
// input rather than ignored.
func textMode(md mode) bool {
	switch md {
	case modeDecline, modeInput, modeCapture, modeFilter, modeSaveView:
		return true
	}
	return false
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	if m.drag != nil && msg.String() == "esc" {
		m.drag = nil
		return nil
	}
	md := m.mode()
	act, ok := lookup(md, msg.String())
	if !ok {
		if textMode(md) {
			return m.forwardToInput(msg)
		}
		return nil
	}
	switch md {
	case modeList, modeBoard, modeDetail:
		return m.mainAction(act)
	case modeStatus:
		return m.statusAction(act)
	case modePriority:
		return m.priorityAction(act)
	case modeDecline:
		return m.declineAction(act)
	case modeBlocked:
		return m.blockedAction(act)
	case modeConfirm:
		return m.confirmAction(act)
	case modeInput:
		return m.inputAction(act)
	case modeCapture:
		return m.captureAction(act)
	case modeFilter:
		return m.filterAction(act)
	case modeSaveView:
		return m.saveViewAction(act)
	case modeViewPick:
		return m.viewPickAction(act)
	case modeEditErr:
		return m.editErrAction(act)
	case modeHelp:
		m.helpAction(act)
	case modeStats:
		m.overlay = ""
	}
	return nil
}

// helpAction scrolls the help overlay or closes it; renderHelp keeps the
// scroll within the text.
func (m *Model) helpAction(act action) {
	switch act {
	case actDown:
		m.helpScroll++
	case actUp:
		if m.helpScroll > 0 {
			m.helpScroll--
		}
	default:
		m.overlay = ""
	}
}

// forwardToInput hands a message to whichever text field the open dialog
// has, and reacts to what was typed.
func (m *Model) forwardToInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.overlay {
	case modeDecline, modeInput, modeSaveView:
		m.input, cmd = m.input.Update(msg)
	case modeFilter:
		m.input, cmd = m.input.Update(msg)
		m.setQuery(m.input.Value())
	case modeCapture:
		cmd = m.cap.update(m, msg)
	}
	return cmd
}

func (m *Model) mainAction(act action) tea.Cmd {
	switch act {
	case actQuit:
		return tea.Quit
	case actDown:
		if m.detail {
			m.detailScroll++
			return nil
		}
		m.move(1)
	case actUp:
		if m.detail {
			if m.detailScroll > 0 {
				m.detailScroll--
			}
			return nil
		}
		m.move(-1)
	case actTop:
		m.move(-1 << 30)
	case actBottom:
		m.move(1 << 30)
	case actPageDown:
		m.move(m.pageSize() / 2)
	case actPageUp:
		m.move(-m.pageSize() / 2)
	case actOpen:
		if m.current() != nil {
			m.detail, m.detailScroll = true, 0
		}
	case actBack:
		m.detail = false
	case actToggleView:
		if m.view == modeList {
			m.view = modeBoard
		} else {
			m.view = modeList
		}
		m.ensureSelection()
	case actSidebar:
		m.sidebarToggle = !m.sidebarToggle
	case actSideNext, actSidePrev:
		m.stepSidebar(act == actSideNext)
	case actColLeft:
		m.moveColumn(-1)
	case actColRight:
		m.moveColumn(1)
	case actMoveLeft:
		return m.moveCard(-1)
	case actMoveRight:
		return m.moveCard(1)
	case actFold:
		m.foldToggle = !m.foldToggle
	case actSort:
		m.sortByAge = !m.sortByAge
		m.ensureSelection()
	case actNextMatch:
		m.move(1, true)
	case actPrevMatch:
		m.move(-1, true)
	case actFilter:
		m.openFilter()
	case actViews:
		if len(m.views) == 0 {
			m.notify(toastInfo, "no saved views yet: / then ctrl+s saves one")
			return nil
		}
		m.overlay = modeViewPick
	case actHelp:
		m.overlay, m.helpScroll = modeHelp, 0
	case actStats:
		m.overlay = modeStats
	case actValidate:
		return m.runValidate()
	case actAdd:
		return m.openCapture()
	default:
		return m.taskAction(act)
	}
	return nil
}

// taskAction is an action on the selected task.
func (m *Model) taskAction(act action) tea.Cmd {
	t := m.current()
	if t == nil {
		return nil
	}
	switch act {
	case actStatus:
		m.overlay = modeStatus
	case actPriority:
		m.overlay = modePriority
	case actRename:
		return m.openInput("rename", t, t.Title)
	case actTags:
		tags := make([]string, len(t.Tags))
		for i, tag := range t.Tags {
			tags[i] = "#" + tag
		}
		return m.openInput("tags", t, strings.Join(tags, " "))
	case actAssign:
		return m.openInput("assign", t, t.Assignee)
	case actLink:
		return m.openInput("link", t, "")
	case actDelete:
		m.confirmID = t.ID
		m.overlay = modeConfirm
	case actEditor:
		return m.openEditor(t)
	case actCopyID:
		m.notify(toastOK, "copied "+t.ID)
		return tea.SetClipboard(t.ID)
	case actCopyPath:
		rel, err := filepath.Rel(m.st.Project, t.Path)
		if err != nil {
			rel = t.Path
		}
		rel = filepath.ToSlash(rel)
		m.notify(toastOK, "copied "+rel)
		return tea.SetClipboard(rel)
	case actOpenFile:
		m.openFile(t)
	}
	return nil
}

// --- the task snapshot and the selection ---

// load reads every task. announce toasts the tasks that appeared since the
// last load, which is how changes from outside are reported.
func (m *Model) load(announce bool) error {
	tasks, err := m.st.Tasks()
	if err != nil {
		return err
	}
	if announce {
		var fresh []string
		for _, t := range tasks {
			if !m.known[t.ID] {
				fresh = append(fresh, t.ID)
			}
		}
		sort.Slice(fresh, func(i, j int) bool { return task.CompareIDs(fresh[i], fresh[j]) < 0 })
		for _, id := range fresh {
			m.notify(toastInfo, m.g.reload+" #"+id+" added outside the TUI")
		}
	}
	m.known = make(map[string]bool, len(tasks))
	for _, t := range tasks {
		m.known[t.ID] = true
	}
	m.all = tasks
	m.fp, _ = fingerprintOf(m.st)
	return nil
}

// reload re-reads the backlog after a change and keeps the selection.
func (m *Model) reload(announce bool) {
	if err := m.load(announce); err != nil {
		m.notify(toastErr, err.Error())
		return
	}
	m.ensureSelection()
}

func (m *Model) find(id string) *task.Task {
	for _, t := range m.all {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// current is the selected task, nil when nothing is selected.
func (m *Model) current() *task.Task {
	if m.selID == "" {
		return nil
	}
	return m.find(m.selID)
}

func (m *Model) setQuery(q string) {
	m.query = q
	m.q = tokens.ParseQuery(q)
	m.ensureSelection()
}

// filtered is every task the filter matches, in no particular order.
func (m *Model) filtered() []*task.Task {
	return m.q.Filter(m.all)
}

func statusRank(s string) int {
	for i, v := range task.Statuses {
		if v == s {
			return i
		}
	}
	return len(task.Statuses)
}

func (m *Model) sortTasks(tasks []*task.Task) {
	if m.sortByAge {
		task.SortByCreated(tasks)
	} else {
		task.SortByPriorityThenCreated(tasks)
	}
}

// listed is what the list view shows, in its order: grouped by status in
// lifecycle order, each group in `backlog list` order.
func (m *Model) listed() []*task.Task {
	var out []*task.Task
	for _, t := range m.filtered() {
		if m.sideStatus == "" || t.Status == m.sideStatus {
			out = append(out, t)
		}
	}
	m.sortTasks(out)
	sort.SliceStable(out, func(i, j int) bool { return statusRank(out[i].Status) < statusRank(out[j].Status) })
	return out
}

// column is what the board shows in status column i.
func (m *Model) column(i int) []*task.Task {
	var out []*task.Task
	for _, t := range m.filtered() {
		if t.Status == task.Statuses[i] {
			out = append(out, t)
		}
	}
	m.sortTasks(out)
	return out
}

// navigable is the sequence j and k move through in the current view.
func (m *Model) navigable() []*task.Task {
	if m.view == modeBoard && !m.detail {
		return m.column(m.boardCol)
	}
	return m.listed()
}

func indexOf(tasks []*task.Task, id string) int {
	for i, t := range tasks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// ensureSelection keeps the selected task selected if it is still shown, and
// otherwise moves to the task now in its place: the neighbour of one that
// disappeared.
func (m *Model) ensureSelection() {
	if m.view == modeBoard && !m.detail {
		if t := m.find(m.selID); t != nil && m.q.Match(t) {
			m.boardCol = statusRank(t.Status)
		}
	}
	if m.detail && m.find(m.selID) != nil {
		return
	}
	tasks := m.navigable()
	if i := indexOf(tasks, m.selID); i >= 0 {
		m.selIdx = i
		return
	}
	if len(tasks) == 0 {
		m.selID, m.selIdx = "", 0
		if m.detail {
			m.detail = false
		}
		return
	}
	if m.selIdx >= len(tasks) {
		m.selIdx = len(tasks) - 1
	}
	if m.selIdx < 0 {
		m.selIdx = 0
	}
	m.selID = tasks[m.selIdx].ID
	m.detail = false
}

// move moves the selection by delta; wrap (for n and N) goes round the ends.
func (m *Model) move(delta int, wrap ...bool) {
	tasks := m.navigable()
	if len(tasks) == 0 {
		return
	}
	i := indexOf(tasks, m.selID)
	if i < 0 {
		i = 0
	}
	n := len(tasks)
	if len(wrap) > 0 && wrap[0] {
		i = ((i+delta)%n + n) % n
	} else {
		i += delta
		if i < 0 {
			i = 0
		}
		if i >= n {
			i = n - 1
		}
	}
	m.selIdx, m.selID = i, tasks[i].ID
}

func (m *Model) pageSize() int {
	if m.h > 6 {
		return m.h - 6
	}
	return 2
}

var sidebarOrder = append([]string{""}, task.Statuses...)

func (m *Model) stepSidebar(next bool) {
	i := 0
	for j, s := range sidebarOrder {
		if s == m.sideStatus {
			i = j
		}
	}
	if next {
		i = (i + 1) % len(sidebarOrder)
	} else {
		i = (i - 1 + len(sidebarOrder)) % len(sidebarOrder)
	}
	m.sideStatus = sidebarOrder[i]
	m.ensureSelection()
}

func (m *Model) moveColumn(delta int) {
	if m.view != modeBoard {
		return
	}
	row := indexOf(m.column(m.boardCol), m.selID)
	if row < 0 {
		row = m.selIdx
	}
	c := m.boardCol + delta
	if c < 0 || c >= len(task.Statuses) {
		return
	}
	m.boardCol = c
	tasks := m.column(c)
	if len(tasks) == 0 {
		m.selID, m.selIdx = "", 0
		return
	}
	if row >= len(tasks) {
		row = len(tasks) - 1
	}
	if row < 0 {
		row = 0
	}
	m.selIdx, m.selID = row, tasks[row].ID
}

// --- toasts ---

func (m *Model) notify(kind toastKind, text string) {
	life := toastLife
	if kind == toastErr {
		life = errorToastLife
	}
	m.toasts = append(m.toasts, toast{text: text, kind: kind, until: m.now().Add(life)})
	if len(m.toasts) > 4 {
		m.toasts = m.toasts[len(m.toasts)-4:]
	}
}

func (m *Model) expireToasts() {
	now := m.now()
	kept := m.toasts[:0]
	for _, t := range m.toasts {
		if now.Before(t.until) {
			kept = append(kept, t)
		}
	}
	m.toasts = kept
}

// checkDisk is the live reload: compare the task folders with the last look
// and re-read everything when anything differs.
func (m *Model) checkDisk() {
	fp, err := fingerprintOf(m.st)
	if err != nil || fp.equal(m.fp) {
		return
	}
	m.reload(true)
}

func itoa(n int) string { return strconv.Itoa(n) }
