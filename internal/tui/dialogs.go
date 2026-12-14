package tui

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/weldnor/backlog/internal/task"
)

func stripANSI(s string) string { return ansi.Strip(s) }

func truncatePlain(s string, w int, tail string) string { return ansi.Truncate(s, w, tail) }

// box draws lines inside a border of the glyph set's kind, w cells wide
// including the border.
func (m *Model) box(title string, lines []string, w int, border color.Color) []string {
	inner := w - 4
	body := make([]string, 0, len(lines)+2)
	if title != "" {
		body = append(body, sAccent.Bold(true).Render(fit(title, inner, m.g.ellipsis)), "")
	}
	for _, l := range lines {
		body = append(body, fit(l, inner, m.g.ellipsis))
	}
	s := lipgloss.NewStyle().
		Border(m.g.border).
		BorderForeground(border).
		Padding(0, 1).
		Render(strings.Join(body, "\n"))
	return strings.Split(s, "\n")
}

// center draws box in the middle of lines.
func (m *Model) center(lines, box []string) []string {
	x, y, _ := m.centerPos(lines, box)
	return overlay(lines, box, x, y)
}

// centerPos is where center puts box, and its width.
func (m *Model) centerPos(lines, box []string) (x, y, bw int) {
	for _, l := range box {
		if width(l) > bw {
			bw = width(l)
		}
	}
	x = (m.w - bw) / 2
	y = (len(lines) - len(box)) / 2
	if y < 1 {
		y = 1
	}
	return x, y, bw
}

// pickerBox centers a titled box whose first body rows are the options acts,
// recording each option row for the mouse.
func (m *Model) pickerBox(lines, box []string, acts []action) []string {
	x, y, bw := m.centerPos(lines, box)
	for i, a := range acts {
		// Below the top border, the title and the blank line after it.
		m.mark(hit{x: x + 2, y: y + 3 + i, w: bw - 4, h: 1, kind: hitPick, act: a})
	}
	return overlay(lines, box, x, y)
}

// keyHints renders the dialog's own keys from the keymap.
func (m *Model) keyHints(md mode) string {
	var parts []string
	for _, b := range keymap[md] {
		if b.label == "" && len(parts) > 0 && sameHelp(keymap[md], b) {
			continue
		}
		parts = append(parts, sKey.Render(m.g.label(b))+" "+sMuted.Render(b.help))
	}
	return strings.Join(parts, "   ")
}

// sameHelp reports whether b repeats the help of an earlier binding, as the
// second half of a j/k pair does.
func sameHelp(bs []binding, b binding) bool {
	for _, o := range bs {
		if o.action == b.action {
			return false
		}
		if o.help == b.help {
			return true
		}
	}
	return false
}

func (m *Model) renderOverlay(lines []string) []string {
	t := m.current()
	dw := m.dialogWidth()
	switch m.overlay {
	case modeStatus:
		if t == nil {
			return lines
		}
		var body []string
		for i, s := range task.Statuses {
			row := sKey.Render(itoa(i+1)) + "  " + statusStyle(s).Render(m.g.statusGlyph(s)+" "+s)
			note := ""
			switch {
			case s == t.Status:
				note = "current"
			case s == task.StatusDeclined:
				note = "needs a reason"
			}
			if note != "" {
				row = fit(row, 30, "") + sMuted.Render(note)
			}
			if s == t.Status {
				row = sSel.Render(fit(row, dw-4, ""))
			}
			body = append(body, row)
		}
		body = append(body, "", sMuted.Render("one key, no confirm: the file moves to .backlog/tasks/<status>/"), m.keyHints(modeStatus))
		acts := make([]action, len(task.Statuses))
		for i := range acts {
			acts[i] = action("pick-" + itoa(i+1))
		}
		return m.pickerBox(lines, m.box("Set status "+m.g.info+" #"+itoa(t.ID)+" "+t.Title, body, dw, colAccent), acts)
	case modePriority:
		if t == nil {
			return lines
		}
		var body []string
		for _, p := range task.Priorities {
			row := sKey.Render(p[:1]) + "  " + priorityStyle(p).Render(m.g.priorityGlyph(p)+" "+p)
			if p == t.Priority {
				row = sSel.Render(fit(fit(row, 30, "")+sMuted.Render("current"), dw-4, ""))
			}
			body = append(body, row)
		}
		body = append(body, "", m.keyHints(modePriority))
		return m.pickerBox(lines, m.box("Set priority "+m.g.info+" #"+itoa(t.ID)+" "+t.Title, body, dw, colAccent),
			[]action{actHigh, actMed, actLow})
	case modeDecline:
		d := m.find(m.declineID)
		if d == nil {
			return lines
		}
		hint := sMuted.Render("shown by show and search, so the decision can be read later")
		if strings.TrimSpace(m.input.Value()) == "" {
			hint = sError.Render("a reason is required to decline")
		}
		body := []string{
			sMuted.Render(m.g.statusGlyph(task.StatusDeclined)+" decline ") + "#" + itoa(d.ID) + " " + d.Title,
			"",
			sFaint.Render("REASON"),
			m.input.View(),
			hint,
			"",
			m.keyHints(modeDecline),
		}
		return m.center(lines, m.box("Decline", body, dw, colMuted))
	case modeBlocked:
		b := m.blocked
		var body []string
		body = append(body, sError.Bold(true).Render(m.g.fail+" #"+itoa(b.err.Task.ID)+" cannot be marked done"), "")
		for i, bl := range b.err.Blockers {
			cursor := "  "
			if i == b.idx {
				cursor = sAccent.Render(m.g.cursor) + " "
			}
			body = append(body, cursor+"blocked by "+statusStyle(bl.Status).Render("#"+itoa(bl.ID)+" "+m.g.statusGlyph(bl.Status)+" "+bl.Status)+" "+bl.Title)
		}
		body = append(body, "", sMuted.Render("finish, decline, or unlink it first"), "", m.keyHints(modeBlocked))
		return m.center(lines, m.box("", body, dw, colError))
	case modeConfirm:
		d := m.find(m.confirmID)
		if d == nil {
			return lines
		}
		body := []string{
			"Delete #" + itoa(d.ID) + " " + d.Title + "?",
			"",
			sMuted.Render("Deleting removes the file and its history with it. Declining it"),
			sMuted.Render("instead (s, then 5) keeps the finding and the reason searchable."),
			"",
			m.keyHints(modeConfirm),
		}
		return m.center(lines, m.box("Delete", body, dw, colError))
	case modeInput:
		title := map[string]string{"rename": "Rename", "tags": "Tags", "assign": "Assign", "link": "Link"}[m.inputOp]
		d := m.find(m.inputID)
		if d == nil {
			return lines
		}
		body := []string{"#" + itoa(d.ID) + " " + d.Title, "", m.input.View()}
		if m.inputOp == "link" {
			body = append(body, sMuted.Render("types: "+strings.Join(task.LinkTypes, ", ")))
		}
		body = append(body, "", m.keyHints(modeInput))
		return m.center(lines, m.box(title, body, dw, colAccent))
	case modeFilter:
		body := []string{
			m.input.View(),
			sMuted.Render(">new|todo|doing|done|declined|open  #tag  !prio  @who  text"),
			sMuted.Render(itoa(len(m.listed()))+" of "+itoa(len(m.all))) + "   " + m.keyHints(modeFilter),
		}
		// At the bottom, like capture: the list narrows as the query is
		// typed, and its first rows are where the matches land.
		box := m.box("Filter", body, m.w-4, colAccent)
		return overlay(lines, box, 2, max(len(lines)-1-len(box), 1))
	case modeSaveView:
		body := []string{sMuted.Render("query: ") + m.query, "", m.input.View(), "", m.keyHints(modeSaveView)}
		return m.center(lines, m.box("Save view", body, dw, colAccent))
	case modeViewPick:
		var body []string
		for i, v := range m.views {
			body = append(body, sKey.Render("v"+itoa(i+1))+"  "+v.Name+"  "+sMuted.Render(v.Query))
		}
		body = append(body, "", sMuted.Render("saved in "+viewsPath(m.configDir())), sKey.Render("esc")+" "+sMuted.Render("cancel"))
		return m.center(lines, m.box("Saved views", body, dw, colAccent))
	case modeEditErr:
		body := []string{sError.Render("The edit was not applied; the task's file is unchanged.")}
		for _, l := range wrap(m.editErr.msg, dw-6) {
			body = append(body, l)
		}
		body = append(body, "", m.keyHints(modeEditErr))
		return m.center(lines, m.box("Edit failed", body, dw, colError))
	case modeCapture:
		return m.renderCapture(lines)
	case modeHelp:
		return m.renderHelp(lines)
	case modeStats:
		return m.center(lines, m.box("Stats", m.statsLines(), dw, colAccent))
	}
	return lines
}

func (m *Model) renderCapture(lines []string) []string {
	c := m.cap
	d := c.draft
	field := func(name, value string, st func(string) string) string {
		if value == "" {
			return sMuted.Render(fit(name, 10, "")) + sFaint.Render(m.g.dash)
		}
		return sMuted.Render(fit(name, 10, "")) + st(value)
	}
	plain := func(s string) string { return sText.Render(s) }
	head := "NEW TASK " + m.g.info + " author: human"
	if m.branch != "" {
		head += " " + m.g.info + " branch: " + m.branch
	}
	body := []string{c.line.View(), ""}
	body = append(body, field("title", d.Title, plain))
	body = append(body, field("priority", d.Priority, func(s string) string {
		return priorityStyle(s).Render(m.g.priorityGlyph(s) + " " + s)
	}))
	tags := make([]string, len(d.Tags))
	for i, t := range d.Tags {
		tags[i] = "#" + t
	}
	body = append(body, field("tags", strings.Join(tags, " "), plain))
	body = append(body, field("assignee", d.Assignee, plain))
	body = append(body, field("status", d.Status, func(s string) string {
		return statusStyle(s).Render(m.g.statusGlyph(s) + " " + s)
	}))
	if len(c.dups) > 0 {
		body = append(body, "", sFaint.Render("MAYBE ALREADY RECORDED "+m.g.info+" search "+m.g.lquote+d.Title+m.g.rquote))
		for i, t := range c.dups {
			cursor := "  "
			if i == c.dupIdx {
				cursor = sAccent.Render(m.g.cursor) + " "
			}
			row := cursor + sMuted.Render(fitRight("#"+itoa(t.ID), 5)) + " " + statusStyle(t.Status).Render(m.g.statusGlyph(t.Status)) + " " + t.Title + "  " + sMuted.Render(t.Status)
			if i == c.dupIdx {
				row = sSel.Render(row)
			}
			body = append(body, row)
		}
	}
	descLabel := "DESCRIPTION"
	if c.inDesc {
		descLabel += " (typing here; tab back to the line)"
	}
	body = append(body, "", sFaint.Render(descLabel))
	body = append(body, strings.Split(c.desc.View(), "\n")...)
	if c.err != "" {
		body = append(body, "", sError.Render(m.g.fail+" "+c.err))
	}
	if c.saving {
		body = append(body, "", sAccent.Render("saving"+m.g.ellipsis))
	}
	body = append(body, "", m.keyHints(modeCapture))
	box := m.box(head, body, m.w-4, colAccent)
	y := len(lines) - 1 - len(box)
	if y < 1 {
		y = 1
	}
	return overlay(lines, box, 2, y)
}

func (m *Model) renderHelp(lines []string) []string {
	kw := 0
	for _, md := range helpModes {
		for _, b := range keymap[md] {
			kw = max(kw, width(m.g.label(b)))
		}
	}
	var body []string
	for _, md := range helpModes {
		body = append(body, sAccent.Render(strings.ToUpper(string(md))))
		for _, b := range keymap[md] {
			// Board and detail share most keys with the list: show only
			// what they add or mean differently.
			if md != modeList && inList(b) {
				continue
			}
			body = append(body, "  "+sKey.Render(fit(m.g.label(b), kw, ""))+" "+b.help)
		}
		body = append(body, "")
	}
	body = append(body, sMuted.Render("There is no undo: reverse a change by making the opposite one."))
	// Two columns when the help is taller than the screen.
	avail := m.h - 6
	if len(body) > avail && m.w >= 100 {
		half := (len(body) + 1) / 2
		left, right := body[:half], body[half:]
		cw := (m.w - 10) / 2
		left = block(left, cw, half, m.g.ellipsis)
		right = block(right, cw, half, m.g.ellipsis)
		body = hjoin("  ", left, right)
	}
	// Taller than the screen even so: scroll, so every key can be read at
	// any size the TUI runs at.
	if len(body) > avail {
		room := avail - 1
		if m.helpScroll > len(body)-room {
			m.helpScroll = len(body) - room
		}
		end := m.helpScroll + room
		footer := sFaint.Render("j/k scroll " + m.g.info + " lines " + itoa(m.helpScroll+1) + "-" + itoa(end) + " of " + itoa(len(body)))
		body = append(append([]string{}, body[m.helpScroll:end]...), footer)
	}
	return overlay(lines, m.box("Keys", body, m.w-4, colAccent), 2, 1)
}

// inList reports whether the list mode has b with the same keys and meaning.
func inList(b binding) bool {
	for _, o := range keymap[modeList] {
		if o.action == b.action && o.help == b.help && strings.Join(o.keys, " ") == strings.Join(b.keys, " ") {
			return true
		}
	}
	return false
}

func (m *Model) statsLines() []string {
	counts := map[string]int{}
	open := 0
	var ages time.Duration
	aged := 0
	for _, t := range m.all {
		counts[t.Status]++
		if task.IsTerminal(t.Status) {
			continue
		}
		open++
		if c, err := time.Parse(time.RFC3339, t.Meta.Created); err == nil {
			ages += m.now().Sub(c)
			aged++
		}
	}
	var out []string
	for _, s := range task.Statuses {
		out = append(out, statusStyle(s).Render(fit(m.g.statusGlyph(s)+" "+s, 14, ""))+fitRight(itoa(counts[s]), 5))
	}
	out = append(out, "", fit("open", 14, "")+fitRight(itoa(open), 5))
	if aged > 0 {
		out = append(out, fit("average age", 14, "")+fitRight(itoa(int((ages/time.Duration(aged)).Hours()/24))+"d", 5))
	}
	out = append(out, fit("total", 14, "")+fitRight(itoa(len(m.all)), 5), "", m.keyHints(modeStats))
	return out
}
