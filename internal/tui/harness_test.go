package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/hooks"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

func TestMain(m *testing.M) {
	// The test binary doubles as the editor the round-trip tests launch.
	if mode := os.Getenv(fakeEditorEnv); mode != "" {
		os.Exit(fakeEditor(mode, os.Args[len(os.Args)-1]))
	}
	// The preview shows creation times in local time; snapshots must not
	// depend on the machine's zone.
	time.Local = time.UTC
	os.Exit(m.Run())
}

const fakeEditorEnv = "BACKLOG_TUI_FAKE_EDITOR"

// fakeEditor edits path the way a person in an editor would: "desc"
// rewrites the description, "break" leaves frontmatter that does not parse,
// "same" saves without changing anything.
func fakeEditor(mode, path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 1
	}
	s := string(data)
	if mode == "fix" {
		s = strings.Replace(s, "title: [unclosed ", "title: ", 1)
		mode = "desc"
	}
	switch mode {
	case "desc":
		end := strings.Index(s[3:], "\n---\n") + 3 + len("\n---\n")
		s = s[:end] + "Rewritten in the editor.\n"
	case "break":
		s = strings.Replace(s, "\ntitle: ", "\ntitle: [unclosed ", 1)
	case "same":
	default:
		return 2
	}
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		return 1
	}
	return 0
}

// clock is the fixed "now" of every test, so ages in snapshots are stable.
var clock = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// seed describes one fixture task; tasks are created in order, so the n-th
// seed gets identifier t000n.
type seed struct {
	title    string
	status   string
	priority string
	tags     []string
	assignee string
	reason   string
	links    []task.Link
	body     string
	files    []string
	source   task.Source
}

// fixture is the backlog most tests use: every status, every priority, a
// declined task with its reason, and a task blocked by an open one.
var fixture = []seed{
	{title: "Watcher misses renames on Windows", status: task.StatusTodo, priority: task.PriorityHigh, tags: []string{"tui", "store"}, assignee: "anton",
		body: "Renaming a task file in Explorer is not picked up\nuntil the next full reload.", files: []string{"internal/store/store.go"},
		source: task.Source{Branch: "main", Commit: "4f2a9c1e0b7d"}},
	{title: "Filter drops tasks with uppercase tags", status: task.StatusNew, priority: task.PriorityMedium, tags: []string{"webui"}},
	{title: "Origin header not checked on PATCH", status: task.StatusNew, priority: task.PriorityHigh, tags: []string{"webui", "security"},
		body: "The web UI accepts a PATCH from any origin."},
	{title: "Board columns overflow at 80 columns", status: task.StatusDoing, priority: task.PriorityMedium, tags: []string{"tui"}, assignee: "claude"},
	{title: "Flaky end-to-end serve test", status: task.StatusDeclined, priority: task.PriorityLow, reason: "Superseded by the rewrite in #4."},
	{title: "Add a version command", status: task.StatusDone, priority: task.PriorityMedium},
	{title: "Release notes for the TUI", status: task.StatusTodo, priority: task.PriorityLow, links: []task.Link{{Type: task.LinkBlockedBy, ID: "t0004"}}},
}

type harness struct {
	t      *testing.T
	st     *store.Store
	m      *Model
	config string
}

// newStore makes an empty backlog in a folder named demo, so the project name
// in the header is the same on every run.
func newStore(t *testing.T) *store.Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Init(dir)
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	return st
}

func create(t *testing.T, st *store.Store, i int, s seed) *task.Task {
	t.Helper()
	p := s.priority
	if p == "" {
		p = task.PriorityMedium
	}
	tk := task.New(s.title, s.body, s.tags, s.files, nil, task.AuthorAgent, p, s.source, clock.Add(-time.Duration(48+i*30)*time.Hour))
	if s.status != "" {
		tk.Status = s.status
	}
	tk.Assignee, tk.Reason, tk.Links = s.assignee, s.reason, s.links
	if err := st.Create(tk); err != nil {
		t.Fatalf("Create(%q): %v", s.title, err)
	}
	return tk
}

// newHarness builds a model on a backlog seeded with seeds (the fixture when
// none are given), at width × height.
func newHarness(t *testing.T, w, h int, opts Options, seeds ...seed) *harness {
	t.Helper()
	st := newStore(t)
	if seeds == nil {
		seeds = fixture
	}
	for i, s := range seeds {
		create(t, st, i, s)
	}
	return openHarness(t, st, w, h, opts)
}

func openHarness(t *testing.T, st *store.Store, w, h int, opts Options) *harness {
	t.Helper()
	if opts.ConfigDir == "" {
		opts.ConfigDir = t.TempDir()
	}
	opts.Now = func() time.Time { return clock }
	opts.NoTick = true
	m, err := New(st, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return &harness{t: t, st: st, m: m, config: opts.ConfigDir}
}

var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
}

// keyMsg is the key press that String()s as name: a named key, ctrl+<x>,
// or a single printable character.
func keyMsg(name string) tea.KeyPressMsg {
	if r, ok := namedKeys[name]; ok {
		return tea.KeyPressMsg{Code: r}
	}
	if rest, ok := strings.CutPrefix(name, "ctrl+"); ok {
		r, _ := utf8.DecodeRuneInString(rest)
		return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
	}
	r, _ := utf8.DecodeRuneInString(name)
	if r == ' ' {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	return tea.KeyPressMsg{Code: r, Text: name}
}

// press sends each key and drops the commands they return (cursor blinks and
// the like). Use do for a key that starts a change.
func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.m.Update(keyMsg(k))
	}
}

// typeText types s character by character into whatever has focus.
func (h *harness) typeText(s string) {
	h.t.Helper()
	for _, r := range s {
		h.press(string(r))
	}
}

// do sends key and runs the command it returns to completion, feeding every
// result the model knows back into it, the way the program loop would.
func (h *harness) do(key string) {
	h.t.Helper()
	_, cmd := h.m.Update(keyMsg(key))
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	h.t.Helper()
	for cmd != nil {
		msg := cmd()
		switch msg := msg.(type) {
		case opDoneMsg, validateMsg, editorDoneMsg, captureEditorMsg:
			_, cmd = h.m.Update(msg)
		case tea.BatchMsg:
			for _, c := range msg {
				h.run(c)
			}
			return
		default:
			return
		}
	}
}

// screen is the rendered screen without escape sequences, trailing spaces
// trimmed from each line.
func (h *harness) screen() string {
	lines := strings.Split(stripANSI(h.m.render()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// tid is the identifier the n-th task a test creates is given, and num is
// its inverse, so that tests can keep naming fixture tasks by number.
func tid(n int) string { return fmt.Sprintf("t%04d", n) }

func num(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "t"))
	return n
}

func (h *harness) find(id int) *task.Task {
	h.t.Helper()
	tk, err := h.st.Find(tid(id))
	if err != nil {
		h.t.Fatalf("Find(%d): %v", id, err)
	}
	return tk
}

func (h *harness) selected() int { return num(h.m.selID) }

func (h *harness) toastsText() string {
	var parts []string
	for _, t := range h.m.toasts {
		parts = append(parts, t.text)
	}
	return strings.Join(parts, "\n")
}

// selectTask moves the selection to id the way a person would not, but
// without depending on where id sits in the list.
func (h *harness) selectTask(id int) {
	h.t.Helper()
	h.m.goTo(tid(id))
	if h.m.selID != tid(id) {
		h.t.Fatalf("could not select #%d", id)
	}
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

// syncExec runs an "interactive" process to completion right away and hands
// its result to the callback, standing in for tea.ExecProcess.
func syncExec(c *exec.Cmd, done tea.ExecCallback) tea.Cmd {
	err := c.Run()
	return func() tea.Msg { return done(err) }
}
