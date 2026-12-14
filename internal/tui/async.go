package tui

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
	"github.com/weldnor/backlog/internal/validate"
)

// opDoneMsg is the result of one ops call: the task as written, or the error,
// and whatever the hooks printed while it ran.
type opDoneMsg struct {
	kind string // what the call was, for routing the result
	id   int
	desc string // the toast on success
	t    *task.Task
	err  error
	out  string
}

// do runs f off the update loop with a buffer of its own as the diagnostics
// writer, so hook output can neither reach the terminal nor block keys.
func (m *Model) do(kind string, id int, desc string, f func(diag io.Writer) (*task.Task, error)) tea.Cmd {
	m.pending++
	return func() tea.Msg {
		var buf bytes.Buffer
		t, err := f(&buf)
		return opDoneMsg{kind: kind, id: id, desc: desc, t: t, err: err, out: buf.String()}
	}
}

// hookLines is hook output squeezed onto one toast line.
func hookLines(out, sep string) string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, " "+sep+" ")
}

func (m *Model) opDone(msg opDoneMsg) tea.Cmd {
	m.pending--
	out := hookLines(msg.out, m.g.info)

	if msg.err != nil {
		var blocked *ops.BlockedError
		switch {
		case errors.As(msg.err, &blocked):
			m.reload(false)
			m.blocked = &blockedState{err: blocked}
			m.overlay = modeBlocked
		case msg.kind == "add" && m.cap != nil:
			m.cap.saving = false
			m.cap.err = refusal(msg.err, out)
		case msg.kind == "edit-file" && m.editErr != nil:
			m.editErr.msg = refusal(msg.err, out)
			m.overlay = modeEditErr
		case errors.Is(msg.err, ops.ErrNoSuchTask):
			m.notify(toastErr, m.g.fail+" task "+itoa(msg.id)+" no longer exists")
			m.reload(false)
		default:
			m.notify(toastErr, m.g.fail+" "+refusal(msg.err, out))
		}
		return nil
	}

	if msg.t != nil && msg.kind == "add" {
		m.known[msg.t.ID] = true
		m.selID = msg.t.ID
		m.cap.cleanup()
		m.cap = nil
		m.overlay = ""
		m.sideStatus = ""
		if !m.q.Match(msg.t) {
			m.setQuery("")
		}
	}
	if msg.kind == "edit-file" && m.editErr != nil {
		m.editErr.cleanup()
		m.editErr = nil
	}
	text := m.g.ok + " " + msg.desc
	if out != "" {
		text += "  " + out
	}
	m.notify(toastOK, text)
	m.reload(false)
	if msg.t != nil && msg.kind != "rm" {
		m.selID = msg.t.ID
		m.ensureSelection()
	}
	return nil
}

// refusal words an error from ops for the person who asked for the change. A
// pre-hook's own explanation is the reason, so it comes first.
func refusal(err error, out string) string {
	var hook *ops.HookError
	if errors.As(err, &hook) && out != "" {
		return out
	}
	if out != "" {
		return err.Error() + "  " + out
	}
	return err.Error()
}

// --- status and priority ---

func (m *Model) statusAction(act action) tea.Cmd {
	t := m.current()
	m.overlay = ""
	if act == actCancel || t == nil {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(string(act), "pick-"))
	if err != nil || n < 1 || n > len(task.Statuses) {
		return nil
	}
	return m.setStatus(t, task.Statuses[n-1])
}

// setStatus is the one way the TUI changes a status: declining asks for a
// reason first; everything else is ops.SetStatus, the path `backlog set` uses.
func (m *Model) setStatus(t *task.Task, status string) tea.Cmd {
	if status == task.StatusDeclined {
		return m.openDecline(t)
	}
	if status == t.Status {
		return nil
	}
	id := t.ID
	return m.do("set", id, "#"+itoa(id)+" "+m.g.arrow+" "+status, func(diag io.Writer) (*task.Task, error) {
		return ops.SetStatus(m.st, diag, id, status)
	})
}

func (m *Model) priorityAction(act action) tea.Cmd {
	t := m.current()
	m.overlay = ""
	if t == nil {
		return nil
	}
	var p string
	switch act {
	case actHigh:
		p = task.PriorityHigh
	case actMed:
		p = task.PriorityMedium
	case actLow:
		p = task.PriorityLow
	default:
		return nil
	}
	id := t.ID
	return m.do("set", id, "#"+itoa(id)+" priority "+p, func(diag io.Writer) (*task.Task, error) {
		return ops.SetPriority(m.st, diag, id, p)
	})
}

// moveCard moves the selected card one column left or right on the board.
func (m *Model) moveCard(delta int) tea.Cmd {
	t := m.current()
	if t == nil || m.view != modeBoard {
		return nil
	}
	i := statusRank(t.Status) + delta
	if i < 0 || i >= len(task.Statuses) {
		return nil
	}
	return m.setStatus(t, task.Statuses[i])
}

// --- decline ---

func (m *Model) newInput(value, placeholder string, w int) textinput.Model {
	in := textinput.New()
	in.Prompt = m.g.cursor + " "
	in.Placeholder = placeholder
	in.SetValue(value)
	in.CursorEnd()
	in.SetWidth(w)
	in.Focus()
	return in
}

func (m *Model) dialogWidth() int {
	w := m.w - 8
	if w > 76 {
		w = 76
	}
	return w
}

func (m *Model) openDecline(t *task.Task) tea.Cmd {
	m.declineID = t.ID
	m.input = m.newInput(t.Reason, "why this will not be done", m.dialogWidth()-6)
	m.overlay = modeDecline
	return nil
}

func (m *Model) declineAction(act action) tea.Cmd {
	if act == actCancel {
		m.overlay = ""
		return nil
	}
	reason := strings.TrimSpace(m.input.Value())
	if reason == "" {
		// The dialog stays open: a decline nobody can audit is what the
		// reason exists to prevent.
		return nil
	}
	m.overlay = ""
	id := m.declineID
	already := false
	if t := m.find(id); t != nil && t.Status == task.StatusDeclined {
		already = true
	}
	return m.do("set", id, "#"+itoa(id)+" "+m.g.arrow+" declined", func(diag io.Writer) (*task.Task, error) {
		if already {
			return ops.ReviseReason(m.st, diag, id, reason)
		}
		return ops.Decline(m.st, diag, id, reason)
	})
}

// --- the blocked-done refusal ---

type blockedState struct {
	err *ops.BlockedError
	idx int
}

func (b *blockedState) blocker() *task.Task { return b.err.Blockers[b.idx] }

func (m *Model) blockedAction(act action) tea.Cmd {
	b := m.blocked
	switch act {
	case actNextItem:
		if b.idx < len(b.err.Blockers)-1 {
			b.idx++
		}
		return nil
	case actPrevItem:
		if b.idx > 0 {
			b.idx--
		}
		return nil
	case actGoTo:
		m.overlay, m.blocked = "", nil
		m.goTo(b.blocker().ID)
		return nil
	case actUnlink:
		m.overlay, m.blocked = "", nil
		id, other := b.err.Task.ID, b.blocker().ID
		link := task.Link{Type: task.LinkBlockedBy, ID: other}
		return m.do("link", id, "#"+itoa(id)+" no longer blocked by #"+itoa(other), func(diag io.Writer) (*task.Task, error) {
			return ops.LinkRemove(m.st, diag, id, link)
		})
	}
	m.overlay, m.blocked = "", nil
	return nil
}

// goTo selects task id, clearing whatever would hide it.
func (m *Model) goTo(id int) {
	t := m.find(id)
	if t == nil {
		m.notify(toastErr, "task "+itoa(id)+" no longer exists")
		return
	}
	if m.sideStatus != "" && m.sideStatus != t.Status {
		m.sideStatus = ""
	}
	if !m.q.Match(t) {
		m.setQuery("")
	}
	m.selID = id
	if m.view == modeBoard {
		m.boardCol = statusRank(t.Status)
	}
	m.ensureSelection()
	m.detailScroll = 0
}

// --- delete ---

func (m *Model) confirmAction(act action) tea.Cmd {
	m.overlay = ""
	if act != actConfirm {
		return nil
	}
	id := m.confirmID
	return m.do("rm", id, "deleted #"+itoa(id), func(diag io.Writer) (*task.Task, error) {
		return ops.Remove(m.st, diag, id)
	})
}

// --- rename, tags, assign, link ---

func (m *Model) openInput(op string, t *task.Task, value string) tea.Cmd {
	placeholder := map[string]string{
		"rename": "title",
		"tags":   "#tag #other",
		"assign": "name, or empty to unassign",
		"link":   "blocked-by 8 " + m.g.info + " -blocked-by 8 removes",
	}[op]
	m.inputOp, m.inputID = op, t.ID
	m.input = m.newInput(value, placeholder, m.dialogWidth()-6)
	m.overlay = modeInput
	return nil
}

func (m *Model) inputAction(act action) tea.Cmd {
	m.overlay = ""
	if act != actConfirm {
		return nil
	}
	id, value := m.inputID, strings.TrimSpace(m.input.Value())
	ref := "#" + itoa(id)
	switch m.inputOp {
	case "rename":
		return m.do("edit", id, ref+" renamed", func(diag io.Writer) (*task.Task, error) {
			return ops.Edit(m.st, diag, id, ops.EditChange{Title: &value})
		})
	case "tags":
		tags := parseTags(value)
		return m.do("edit", id, ref+" tags updated", func(diag io.Writer) (*task.Task, error) {
			return ops.Edit(m.st, diag, id, ops.EditChange{Tags: &tags})
		})
	case "assign":
		desc := ref + " assigned to " + value
		if value == "" {
			desc = ref + " unassigned"
		}
		return m.do("assign", id, desc, func(diag io.Writer) (*task.Task, error) {
			return ops.Assign(m.st, diag, id, value)
		})
	case "link":
		link, remove, err := parseLink(value)
		if err != nil {
			m.notify(toastErr, m.g.fail+" "+err.Error())
			return nil
		}
		if remove {
			return m.do("link", id, ref+" "+link.Type+" #"+itoa(link.ID)+" removed", func(diag io.Writer) (*task.Task, error) {
				return ops.LinkRemove(m.st, diag, id, link)
			})
		}
		return m.do("link", id, ref+" "+link.Type+" #"+itoa(link.ID), func(diag io.Writer) (*task.Task, error) {
			return ops.LinkAdd(m.st, diag, id, link)
		})
	}
	return nil
}

// parseTags reads "#a b, c" as the tags a, b and c.
func parseTags(s string) []string {
	tags := []string{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
		if f = strings.TrimPrefix(f, "#"); f != "" {
			tags = append(tags, f)
		}
	}
	return task.NormalizeTags(tags)
}

// parseLink reads "<type> <id>", or "-<type> <id>" to remove; a bare id is a
// related link.
func parseLink(s string) (task.Link, bool, error) {
	f := strings.Fields(s)
	remove := false
	if len(f) > 0 && strings.HasPrefix(f[0], "-") {
		remove = true
		f[0] = strings.TrimPrefix(f[0], "-")
		if f[0] == "" {
			f = f[1:]
		}
	}
	typ := task.LinkRelated
	switch len(f) {
	case 1:
	case 2:
		typ, f = f[0], f[1:]
	default:
		return task.Link{}, false, errors.New("expected <type> <id>, e.g. blocked-by 8")
	}
	if !task.ValidLinkType(typ) {
		return task.Link{}, false, errors.New("unknown link type " + strconv.Quote(typ) + ", expected one of " + strings.Join(task.LinkTypes, ", "))
	}
	id, err := strconv.Atoi(strings.TrimPrefix(f[0], "#"))
	if err != nil || id <= 0 {
		return task.Link{}, false, errors.New(strconv.Quote(f[0]) + " is not a task identifier")
	}
	return task.Link{Type: typ, ID: id}, remove, nil
}

// --- validate ---

type validateMsg struct {
	report *validate.Report
	err    error
}

func (m *Model) runValidate() tea.Cmd {
	if m.validating {
		return nil
	}
	m.validating = true
	st, version := m.st, m.opts.Version
	return func() tea.Msg {
		r, err := validate.Run(st, validate.Options{Version: version})
		return validateMsg{report: r, err: err}
	}
}

func (m *Model) validateDone(msg validateMsg) {
	m.validating = false
	switch {
	case msg.err != nil:
		m.notify(toastErr, "validate: "+msg.err.Error())
	case msg.report.Errors == 0 && msg.report.Warnings == 0:
		m.notify(toastOK, m.g.ok+" validate: clean")
	default:
		text := "validate: " + itoa(msg.report.Errors) + " error(s), " + itoa(msg.report.Warnings) + " warning(s)"
		if len(msg.report.Findings) > 0 {
			text += " " + m.g.info + " " + msg.report.Findings[0].Message
		}
		kind := toastWarn
		if msg.report.Errors > 0 {
			kind = toastErr
		}
		m.notify(kind, text+" (backlog validate for all)")
	}
}
