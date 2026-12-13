package tui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
)

// The editor round-trip edits a temporary copy, never the task's file. On
// return the edited copy is compared with the copy as it was opened - not
// with the file on disk - so only the fields the person changed are applied,
// through ops, and an outside edit to any other field meanwhile survives.

type editState struct {
	id     int
	name   string // the task's file name and folder, for Parse
	folder string
	tmp    string
	orig   []byte
	msg    string
}

func (e *editState) cleanup() {
	if e != nil && e.tmp != "" {
		os.Remove(e.tmp)
	}
}

type editorDoneMsg struct {
	err error
}

type captureEditorMsg struct {
	err error
}

// editorCommand is the command that edits path: $VISUAL, then $EDITOR, then
// the platform default. A value naming an existing file is run as is, so a
// path with spaces works; otherwise it is split into a command and its
// arguments, as in `code -w`.
func (m *Model) editorCommand(path string) *exec.Cmd {
	ed := m.opts.Editor
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if ed == "" {
			ed = os.Getenv(v)
		}
	}
	if ed == "" {
		if runtime.GOOS == "windows" {
			ed = "notepad"
		} else {
			ed = "vi"
		}
	}
	if _, err := os.Stat(ed); err == nil {
		return exec.Command(ed, path)
	}
	f := strings.Fields(ed)
	return exec.Command(f[0], append(f[1:], path)...)
}

func (m *Model) exec(c *exec.Cmd, done tea.ExecCallback) tea.Cmd {
	if m.opts.Exec != nil {
		return m.opts.Exec(c, done)
	}
	return tea.ExecProcess(c, done)
}

func (m *Model) openEditor(t *task.Task) tea.Cmd {
	data, err := os.ReadFile(t.Path)
	if err != nil {
		m.notify(toastErr, m.g.fail+" "+err.Error())
		return nil
	}
	f, err := os.CreateTemp("", fmt.Sprintf("backlog-%03d-*.md", t.ID))
	if err == nil {
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		m.notify(toastErr, m.g.fail+" "+err.Error())
		return nil
	}
	m.editErr = &editState{id: t.ID, name: filepath.Base(t.Path), folder: t.Status, tmp: f.Name(), orig: data}
	return m.launchEditor()
}

func (m *Model) launchEditor() tea.Cmd {
	return m.exec(m.editorCommand(m.editErr.tmp), func(err error) tea.Msg { return editorDoneMsg{err: err} })
}

func (m *Model) editorDone(msg editorDoneMsg) tea.Cmd {
	e := m.editErr
	if e == nil {
		return nil
	}
	if msg.err != nil {
		m.failEdit("the editor failed: " + msg.err.Error())
		return nil
	}
	edited, err := os.ReadFile(e.tmp)
	if err != nil {
		m.failEdit(err.Error())
		return nil
	}
	if bytes.Equal(edited, e.orig) {
		e.cleanup()
		m.editErr = nil
		m.notify(toastInfo, "no changes")
		return nil
	}
	before, err := parseCopy(e, e.orig)
	if err != nil {
		m.failEdit(err.Error())
		return nil
	}
	after, err := parseCopy(e, edited)
	if err != nil {
		m.failEdit(err.Error())
		return nil
	}
	if msg := newError(before, after); msg != "" {
		m.failEdit(msg)
		return nil
	}
	change, fields := diffTasks(before, after)
	if len(fields) == 0 {
		e.cleanup()
		m.editErr = nil
		m.notify(toastInfo, "no changes to apply")
		return nil
	}
	id := e.id
	return m.do("edit-file", id, "#"+itoa(id)+" wrote "+strings.Join(fields, ", "), func(diag io.Writer) (*task.Task, error) {
		return ops.Update(m.st, diag, id, change)
	})
}

func (m *Model) failEdit(msg string) {
	m.editErr.msg = msg
	m.overlay = modeEditErr
}

// parseCopy reads an edited copy the way the store would read the file, and
// new errors are checked by newError.
func parseCopy(e *editState, data []byte) (*task.Task, error) {
	return task.Parse(e.name, e.folder, data)
}

// newError is the first error-severity issue in after that before did not
// already have: an edit may not break the file, but an old problem is not
// a reason to refuse an unrelated change.
func newError(before, after *task.Task) string {
	had := map[string]bool{}
	for _, is := range before.Issues {
		had[is.Message] = true
	}
	for _, is := range after.Issues {
		if is.Severity == task.SeverityError && !had[is.Message] {
			return is.Message
		}
	}
	return ""
}

// diffTasks is the change that turns before into after, and the names of the
// fields it touches. The status is the folder's, so an edited copy cannot
// change it; neither can it change metadata, which the tool owns.
func diffTasks(before, after *task.Task) (ops.Change, []string) {
	var c ops.Change
	var fields []string
	edit := &ops.EditChange{}
	if after.Title != before.Title {
		edit.Title = &after.Title
		fields = append(fields, "title")
	}
	if after.Body != before.Body {
		body := after.Body
		edit.Description = &body
		fields = append(fields, "description")
	}
	if !reflect.DeepEqual(nonNil(after.Tags), nonNil(before.Tags)) {
		tags := nonNil(after.Tags)
		edit.Tags = &tags
		fields = append(fields, "tags")
	}
	if !reflect.DeepEqual(after.Links, before.Links) && !(len(after.Links) == 0 && len(before.Links) == 0) {
		links := append([]task.Link{}, after.Links...)
		edit.Links = &links
		fields = append(fields, "links")
	}
	if edit.Title != nil || edit.Description != nil || edit.Tags != nil || edit.Links != nil {
		c.Edit = edit
	}
	set := &ops.SetChange{}
	if after.Priority != before.Priority {
		set.Priority = after.Priority
		fields = append(fields, "priority")
	}
	if after.Reason != before.Reason {
		reason := after.Reason
		set.Reason = &reason
		fields = append(fields, "reason")
	}
	if set.Priority != "" || set.Reason != nil {
		c.Set = set
	}
	if after.Assignee != before.Assignee {
		c.Assign = &ops.AssignChange{Assignee: after.Assignee}
		fields = append(fields, "assignee")
	}
	return c, fields
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (m *Model) editErrAction(act action) tea.Cmd {
	m.overlay = ""
	if act == actReopen && m.editErr != nil {
		return m.launchEditor()
	}
	m.editErr.cleanup()
	m.editErr = nil
	m.notify(toastInfo, "edit discarded; the task is unchanged")
	return nil
}

// editCaptureDescription writes capture's description in the editor.
func (m *Model) editCaptureDescription() tea.Cmd {
	c := m.cap
	if c.editorTmp == "" {
		f, err := os.CreateTemp("", "backlog-new-*.md")
		if err != nil {
			c.err = err.Error()
			return nil
		}
		f.Close()
		c.editorTmp = f.Name()
	}
	if err := os.WriteFile(c.editorTmp, []byte(c.desc.Value()), 0o600); err != nil {
		c.err = err.Error()
		return nil
	}
	return m.exec(m.editorCommand(c.editorTmp), func(err error) tea.Msg { return captureEditorMsg{err: err} })
}

func (m *Model) captureEditorDone(msg captureEditorMsg) {
	c := m.cap
	if c == nil {
		return
	}
	if msg.err != nil {
		c.err = "the editor failed: " + msg.err.Error()
		return
	}
	data, err := os.ReadFile(c.editorTmp)
	if err != nil {
		c.err = err.Error()
		return
	}
	c.desc.SetValue(strings.TrimRight(string(data), "\r\n"))
}

// openFile opens the task's first recorded file with the platform's default
// application, without waiting for it.
func (m *Model) openFile(t *task.Task) {
	if len(t.Meta.Source.Files) == 0 {
		m.notify(toastInfo, "#"+itoa(t.ID)+" records no files")
		return
	}
	path := t.Meta.Source.Files[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(m.st.Project, filepath.FromSlash(path))
	}
	open := m.opts.Open
	if open == nil {
		open = platformOpen
	}
	if err := open(path); err != nil {
		m.notify(toastErr, m.g.fail+" "+err.Error())
		return
	}
	m.notify(toastOK, "opened "+t.Meta.Source.Files[0])
}

func platformOpen(path string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("cmd", "/c", "start", "", path)
	case "darwin":
		c = exec.Command("open", path)
	default:
		c = exec.Command("xdg-open", path)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
