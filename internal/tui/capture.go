package tui

import (
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/search"
	"github.com/weldnor/backlog/internal/task"
	"github.com/weldnor/backlog/internal/tokens"
)

// maxDuplicates is how many possibly-duplicate tasks capture lists.
const maxDuplicates = 5

// captureState is the quick-capture overlay: one line in the capture-token
// grammar, an optional description, and the tasks `backlog search` finds for
// the title so far, so a duplicate is noticed before it is saved.
type captureState struct {
	line      textinput.Model
	desc      textarea.Model
	inDesc    bool
	draft     tokens.Draft
	dups      []*task.Task
	dupIdx    int // -1 while no duplicate is chosen
	err       string
	saving    bool
	editorTmp string
}

func (m *Model) openCapture() tea.Cmd {
	w := m.w - 10
	if w < 40 {
		w = 40
	}
	line := textinput.New()
	line.Prompt = m.g.cursor + " "
	line.Placeholder = "Title #tag !high @who >todo"
	line.SetWidth(w)
	desc := textarea.New()
	desc.Placeholder = "description (optional)"
	desc.ShowLineNumbers = false
	desc.Prompt = m.g.vsep + " "
	desc.SetWidth(w)
	desc.SetHeight(3)
	m.cap = &captureState{line: line, desc: desc, dupIdx: -1}
	m.overlay = modeCapture
	return m.cap.line.Focus()
}

// update types into whichever field has focus and re-parses the line.
func (c *captureState) update(m *Model, msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if c.inDesc {
		c.desc, cmd = c.desc.Update(msg)
		return cmd
	}
	before := c.line.Value()
	c.line, cmd = c.line.Update(msg)
	if c.line.Value() != before {
		c.reparse(m.all)
	}
	return cmd
}

func (c *captureState) reparse(all []*task.Task) {
	c.draft = tokens.ParseDraft(c.line.Value())
	c.err = ""
	c.dups = nil
	c.dupIdx = -1
	if c.draft.Title == "" {
		return
	}
	// Every status, done and declined included: a declined duplicate is the
	// one most worth seeing, since its reason says why not to record it again.
	results, _ := search.Search(all, c.draft.Title, false)
	for _, r := range results {
		if len(c.dups) == maxDuplicates {
			break
		}
		c.dups = append(c.dups, r.Task)
	}
}

func (m *Model) captureAction(act action) tea.Cmd {
	c := m.cap
	switch act {
	case actCancel:
		c.cleanup()
		m.cap, m.overlay = nil, ""
		return nil
	case actField:
		c.inDesc = !c.inDesc
		if c.inDesc {
			c.line.Blur()
			return c.desc.Focus()
		}
		c.desc.Blur()
		return c.line.Focus()
	case actIntoList:
		if c.dupIdx < len(c.dups)-1 {
			c.dupIdx++
		}
		return nil
	case actPrevItem:
		if c.dupIdx >= 0 {
			c.dupIdx--
		}
		return nil
	case actInEditor:
		return m.editCaptureDescription()
	case actConfirm:
		if c.dupIdx >= 0 {
			id := c.dups[c.dupIdx].ID
			c.cleanup()
			m.cap, m.overlay = nil, ""
			m.goTo(id)
			m.detail, m.detailScroll = true, 0
			return nil
		}
		if c.saving {
			return nil
		}
		d := tokens.ParseDraft(c.line.Value())
		if strings.TrimSpace(d.Title) == "" {
			c.err = "a title is required"
			return nil
		}
		c.saving = true
		req := ops.AddRequest{
			Title:       d.Title,
			Description: c.desc.Value(),
			Tags:        d.Tags,
			Author:      task.AuthorHuman,
			Priority:    d.Priority,
			Assignee:    d.Assignee,
			Status:      d.Status,
		}
		return m.do("add", "", "added "+d.Title, func(diag io.Writer) (*task.Task, error) {
			return ops.Add(m.st, diag, req)
		})
	}
	return nil
}

func (c *captureState) cleanup() {
	if c != nil && c.editorTmp != "" {
		os.Remove(c.editorTmp)
		c.editorTmp = ""
	}
}

// --- filter ---

func (m *Model) openFilter() {
	m.input = m.newInput(m.query, ">open #tag !high @who text", m.w-12)
	m.overlay = modeFilter
}

func (m *Model) filterAction(act action) tea.Cmd {
	switch act {
	case actCancel:
		m.setQuery("")
		m.overlay = ""
	case actConfirm:
		m.overlay = ""
	case actSave:
		if strings.TrimSpace(m.query) == "" {
			m.notify(toastErr, m.g.fail+" type a filter before saving it")
			return nil
		}
		m.input = m.newInput("", "view name", m.dialogWidth()-6)
		m.overlay = modeSaveView
	}
	return nil
}
