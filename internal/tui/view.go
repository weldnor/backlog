package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/weldnor/backlog/internal/task"
)

// View draws the whole screen. Every pane is a block of lines of exact width,
// joined side by side, so the layout is a pure function of the model and the
// terminal size.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "backlog " + m.project
	if !m.opts.NoMouse {
		// Cell motion reports movement only while a button is held: enough
		// for a drag, and no traffic while the pointer merely hovers.
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func (m *Model) render() string {
	m.hits = m.hits[:0]
	if m.w == 0 || m.h == 0 {
		return ""
	}
	if m.w < minWidth || m.h < minHeight {
		msg := []string{
			"The terminal is too small for backlog tui.",
			fmt.Sprintf("It needs %d%s%d; this one is %d%s%d.", minWidth, m.g.times, minHeight, m.w, m.g.times, m.h),
			"Enlarge it, or press q to quit.",
		}
		return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, sMuted.Render(strings.Join(msg, "\n")))
	}
	bodyH := m.h - 2
	var body []string
	switch {
	case m.detail:
		body = m.renderDetail(m.w, bodyH)
	case m.view == modeBoard:
		body = m.renderBoard(m.w, bodyH)
	default:
		body = m.renderListLayout(m.w, bodyH)
	}
	lines := append([]string{m.renderHeader()}, body...)
	lines = append(lines, m.renderKeyBar())
	lines = m.renderOverlay(lines)
	lines = m.renderToasts(lines)
	return strings.Join(lines, "\n")
}

func (m *Model) renderHeader() string {
	left := sAccent.Bold(true).Render(m.g.logo+" backlog") + "  " + sMuted.Render(m.project)
	if m.branch != "" {
		left += "  " + sMuted.Render(m.g.branch+" "+m.branch)
	}
	view := "list"
	if m.view == modeBoard {
		view = "board"
	}
	sortBy := "priority, age"
	if m.sortByAge {
		sortBy = "age"
	}
	right := sMuted.Render("view ") + sText.Render(view) + sMuted.Render("  sort ") + sText.Render(sortBy)
	if m.pending > 0 {
		right += "  " + sAccent.Render("working"+m.g.ellipsis)
	}
	right += "  " + sOK.Render(m.g.live+" live")
	gap := m.w - width(left) - width(right)
	if gap < 1 {
		return fit(left, m.w, m.g.ellipsis)
	}
	return left + strings.Repeat(" ", gap) + right
}

var barWords = map[action]string{
	actDown: "move", actOpen: "open", actAdd: "add", actStatus: "status", actPriority: "priority",
	actEditor: "edit", actFilter: "filter", actHelp: "help", actQuit: "quit", actColLeft: "column",
	actMoveLeft: "move card", actBack: "back",
}

func (m *Model) renderKeyBar() string {
	md := m.mode()
	label := strings.ToUpper(string(md))
	parts := []string{sMode.Render(label)}
	for _, b := range keymap[md] {
		if !b.bar {
			continue
		}
		word := barWords[b.action]
		if b.action == actToggleView {
			word = "board"
			if m.view == modeBoard {
				word = "list"
			}
		}
		if b.action == actDown && md == modeDetail {
			word = "scroll"
		}
		if word == "" || b.group == grpDialog {
			word = b.help
		}
		parts = append(parts, sKey.Render(m.g.label(b))+" "+sMuted.Render(word))
	}
	// Too wide: drop entries before the last two (help and quit, or a
	// dialog's way out), which must stay visible at any width.
	for len(parts) > 3 && width(strings.Join(parts, "  ")) > m.w {
		parts = append(parts[:len(parts)-3], parts[len(parts)-2:]...)
	}
	return fit(strings.Join(parts, "  "), m.w, m.g.ellipsis)
}

// --- list layout ---

func (m *Model) sidebarShown() bool {
	if m.w < mediumWidth {
		return false
	}
	return (m.w >= wideWidth) != m.sidebarToggle
}

func (m *Model) renderListLayout(w, h int) []string {
	var cols [][]string
	rest, x := w, 0
	if m.sidebarShown() {
		cols = append(cols, m.renderSidebar(22, h))
		rest -= 22 + 1
		x += 22 + 1
	}
	if m.w >= mediumWidth {
		pw := rest * 2 / 5
		if pw > 60 {
			pw = 60
		}
		lw := rest - pw - 1
		cols = append(cols, m.renderList(x, lw, h), m.renderPreview(pw, h))
	} else {
		cols = append(cols, m.renderList(x, rest, h))
	}
	return hjoin(sLine.Render(m.g.vsep), cols...)
}

func (m *Model) renderSidebar(w, h int) []string {
	var lines []string
	cap := func(s string) string { return " " + sFaint.Render(s) }
	lines = append(lines, cap("STATUS"))
	counts := map[string]int{}
	for _, t := range m.all {
		counts[t.Status]++
	}
	for _, s := range sidebarOrder {
		name, glyph, st, n := "all", m.g.all, sText, len(m.all)
		if s != "" {
			name, glyph, st, n = s, m.g.statusGlyph(s), statusStyle(s), counts[s]
		}
		left := " " + st.Render(glyph) + " " + name
		line := fit(left, w-4, m.g.ellipsis) + fitRight(sMuted.Render(itoa(n)), 3) + " "
		if s == m.sideStatus {
			line = sSel.Render(sAccent.Render(stripANSI(line)))
		}
		if m.dropping(s) {
			// The arrow stands in for the count, so it reads under NO_COLOR.
			line = sDrop.Render(fit(stripANSI(left), w-4, m.g.ellipsis) + fitRight(m.g.down, 3) + " ")
		}
		m.mark(hit{x: 0, y: bodyTop + len(lines), w: w, h: 1, kind: hitSidebar, status: s})
		lines = append(lines, line)
	}
	lines = append(lines, "", cap("PRIORITY"))
	pc := map[string]int{}
	for _, t := range m.all {
		pc[t.Priority]++
	}
	for _, p := range task.Priorities {
		left := " " + priorityStyle(p).Render(m.g.priorityGlyph(p)) + " " + p
		lines = append(lines, fit(left, w-4, m.g.ellipsis)+fitRight(sMuted.Render(itoa(pc[p])), 3)+" ")
	}
	lines = append(lines, "", cap("TAGS"))
	tc := map[string]int{}
	for _, t := range m.all {
		for _, tag := range t.Tags {
			tc[strings.ToLower(tag)]++
		}
	}
	tags := make([]string, 0, len(tc))
	for tag := range tc {
		tags = append(tags, tag)
	}
	sort.Slice(tags, func(i, j int) bool {
		if tc[tags[i]] != tc[tags[j]] {
			return tc[tags[i]] > tc[tags[j]]
		}
		return tags[i] < tags[j]
	})
	room := h - len(lines) - 2
	for i, tag := range tags {
		if i >= room {
			break
		}
		lines = append(lines, fit(" "+sMuted.Render("#"+tag), w-4, m.g.ellipsis)+fitRight(sMuted.Render(itoa(tc[tag])), 3)+" ")
	}
	open := 0
	for _, t := range m.all {
		if !task.IsTerminal(t.Status) {
			open++
		}
	}
	out := block(lines, w, h, m.g.ellipsis)
	out[h-1] = fit(" "+sMuted.Render("open "+itoa(open)), w, m.g.ellipsis)
	return out
}

type listRow struct {
	header string
	status string // the group a heading starts
	t      *task.Task
}

// renderList draws the list pane with its left edge at screen column x.
func (m *Model) renderList(x, w, h int) []string {
	m.mark(hit{x: x, y: bodyTop, w: w, h: h, kind: hitList})
	shown := m.listed()
	filterLabel := m.query
	if filterLabel == "" {
		filterLabel = "none"
	}
	if m.sideStatus != "" {
		filterLabel += "  " + m.g.info + " sidebar >" + m.sideStatus
	}
	count := itoa(len(shown)) + " of " + itoa(len(m.all))
	head := " " + sAccent.Render("/") + " " + sMuted.Render("filter: ") + sText.Render(filterLabel)
	head = fit(head, w-width(count)-2, m.g.ellipsis) + sMuted.Render(count) + "  "

	idW, pW, tagW, whoW, ageW := task.IDLength, width(m.g.priorityGlyph(task.PriorityHigh)), 18, 9, 5
	if w < 90 {
		tagW, whoW = 12, 7
	}
	titleW := w - (2 + idW + 1 + pW + 1 + 1 + tagW + 1 + whoW + 1 + ageW + 1)
	if titleW < 10 {
		titleW = 10
	}
	cols := sFaint.Render(fit("  "+fitRight("ID", idW)+" "+fit("P", pW, "")+" "+fit("TITLE", titleW, ""), w-(tagW+whoW+ageW+3), "") +
		fit("TAGS", tagW, "") + " " + fit("WHO", whoW, "") + " " + fitRight("AGE", ageW) + " ")

	var rows []listRow
	last := ""
	for _, t := range shown {
		if t.Status != last {
			n := 0
			for _, u := range shown {
				if u.Status == t.Status {
					n++
				}
			}
			header := " " + statusStyle(t.Status).Render(m.g.statusGlyph(t.Status)+" "+strings.ToUpper(t.Status)) + " " + sFaint.Render(itoa(n))
			if m.dropping(t.Status) {
				// The group a held row would land in, in words as well as
				// colour so it reads under NO_COLOR.
				header = sDrop.Render(fit(stripANSI(header)+"  "+m.g.down+" drop: set "+t.Status, w, m.g.ellipsis))
			}
			rows = append(rows, listRow{header: header, status: t.Status})
			last = t.Status
		}
		rows = append(rows, listRow{t: t})
	}

	avail := h - 2
	sel := -1
	for i, r := range rows {
		if r.t != nil && r.t.ID == m.selID {
			sel = i
		}
	}
	if sel >= 0 {
		if sel < m.listOffset {
			m.listOffset = sel
			if sel > 0 && rows[sel-1].t == nil {
				m.listOffset = sel - 1
			}
		}
		if sel >= m.listOffset+avail {
			m.listOffset = sel - avail + 1
		}
	}
	if m.listOffset > len(rows)-avail {
		m.listOffset = len(rows) - avail
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}

	lines := []string{head, cols}
	if len(shown) == 0 {
		msg := "no tasks"
		if !m.q.Empty() || m.sideStatus != "" {
			msg = "no tasks match the filter"
		}
		lines = append(lines, "", "  "+sMuted.Render(msg))
	}
	for i := m.listOffset; i < len(rows) && len(lines) < h; i++ {
		r := rows[i]
		if r.t == nil {
			m.mark(hit{x: x, y: bodyTop + len(lines), w: w, h: 1, kind: hitGroup, status: r.status})
			lines = append(lines, r.header)
			continue
		}
		m.mark(hit{x: x, y: bodyTop + len(lines), w: w, h: 1, kind: hitRow, id: r.t.ID, status: r.t.Status})
		lines = append(lines, m.renderRow(r.t, w, idW, pW, titleW, tagW, whoW, ageW))
	}
	return block(lines, w, h, m.g.ellipsis)
}

func (m *Model) renderRow(t *task.Task, w, idW, pW, titleW, tagW, whoW, ageW int) string {
	selected := t.ID == m.selID
	cursor := " "
	if selected {
		cursor = m.g.cursor
	}
	titleStyle := sText
	if task.IsTerminal(t.Status) {
		titleStyle = sMuted
	}
	title := t.Title
	if width(title) > titleW {
		title = truncatePlain(title, titleW, m.g.ellipsis)
	}
	tags := make([]string, len(t.Tags))
	for i, tag := range t.Tags {
		tags[i] = "#" + tag
	}
	who := t.Assignee
	line := sAccent.Render(cursor) + " " +
		sMuted.Render(fitRight(t.ID, idW)) + " " +
		priorityStyle(t.Priority).Render(fit(m.g.priorityGlyph(t.Priority), pW, "")) + " " +
		fit(highlight(title, m.q.Text, titleStyle), titleW, m.g.ellipsis) + " " +
		sMuted.Render(fit(strings.Join(tags, " "), tagW, m.g.ellipsis)) + " " +
		sMuted.Render(fit(who, whoW, m.g.ellipsis)) + " " +
		sMuted.Render(fitRight(m.age(t), ageW)) + " "
	line = fit(line, w, m.g.ellipsis)
	if selected {
		line = sSel.Render(line)
	}
	return line
}

// age is how long ago the task was created, in the largest whole unit.
func (m *Model) age(t *task.Task) string {
	created, err := time.Parse(time.RFC3339, t.Meta.Created)
	if err != nil {
		return m.g.dash
	}
	d := m.now().Sub(created)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + "h"
	case d < 365*24*time.Hour:
		return itoa(int(d.Hours()/24)) + "d"
	}
	return itoa(int(d.Hours()/24/365)) + "y"
}

// --- preview and detail ---

func (m *Model) taskLines(t *task.Task, w int) []string {
	if t == nil {
		return []string{"", " " + sMuted.Render("nothing selected")}
	}
	field := func(name, value string, st lipgloss.Style) []string {
		if value == "" {
			value = m.g.dash
		}
		var out []string
		for i, l := range wrap(value, w-12) {
			label := ""
			if i == 0 {
				label = name
			}
			out = append(out, " "+sMuted.Render(fit(label, 10, ""))+st.Render(l))
		}
		return out
	}
	head := " " + sMuted.Render("#"+t.ID+" "+m.g.info+" ") +
		statusStyle(t.Status).Render(m.g.statusGlyph(t.Status)+" "+t.Status) + sMuted.Render(" "+m.g.info+" ") +
		priorityStyle(t.Priority).Render(m.g.priorityGlyph(t.Priority)+" "+t.Priority)
	lines := []string{"", head, ""}
	for _, l := range wrap(t.Title, w-2) {
		lines = append(lines, " "+sBold.Render(l))
	}
	lines = append(lines, "")
	tags := make([]string, len(t.Tags))
	for i, tag := range t.Tags {
		tags[i] = "#" + tag
	}
	created := t.Meta.Created
	if ts, err := time.Parse(time.RFC3339, created); err == nil {
		created = ts.Local().Format("2006-01-02 15:04")
	}
	if t.Meta.Author != "" {
		created += " " + m.g.info + " " + t.Meta.Author
	}
	source := t.Meta.Source.Branch
	if t.Meta.Source.Commit != "" {
		c := t.Meta.Source.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		if source != "" {
			source += " @ "
		}
		source += c
	}
	links := make([]string, len(t.Links))
	for i, l := range t.Links {
		links[i] = l.Type + " " + m.g.arrow + " #" + l.ID
	}
	assignee := t.Assignee
	if assignee == "" {
		assignee = m.g.dash + " unassigned"
	}
	lines = append(lines, field("tags", strings.Join(tags, " "), sText)...)
	lines = append(lines, field("assignee", assignee, sText)...)
	lines = append(lines, field("created", created, sText)...)
	lines = append(lines, field("source", source, sText)...)
	lines = append(lines, field("files", strings.Join(t.Meta.Source.Files, ", "), sInfo)...)
	lines = append(lines, field("links", strings.Join(links, ", "), sText)...)
	if len(t.Meta.Refs) > 0 {
		lines = append(lines, field("refs", strings.Join(t.Meta.Refs, ", "), sText)...)
	}
	if t.Status == task.StatusDeclined || t.Reason != "" {
		lines = append(lines, "")
		for i, l := range wrap(t.Reason, w-12) {
			label := "reason " + m.g.cursor
			if i > 0 {
				label = ""
			}
			lines = append(lines, " "+sMuted.Render(fit(label, 10, ""))+sText.Render(l))
		}
	}
	lines = append(lines, " "+sLine.Render(strings.Repeat(m.g.hsep, max(w-2, 1))))
	body := strings.TrimRight(t.Body, "\n")
	if strings.TrimSpace(body) == "" {
		lines = append(lines, " "+sFaint.Render("no description"))
	}
	for _, l := range wrap(body, w-2) {
		lines = append(lines, " "+sText.Render(l))
	}
	return lines
}

func (m *Model) renderPreview(w, h int) []string {
	return block(m.taskLines(m.current(), w), w, h, m.g.ellipsis)
}

func (m *Model) renderDetail(w, h int) []string {
	inner := w
	if inner > 110 {
		inner = 110
	}
	lines := m.taskLines(m.current(), inner)
	if m.detailScroll > len(lines)-h {
		m.detailScroll = max(len(lines)-h, 0)
	}
	lines = lines[m.detailScroll:]
	return block(lines, w, h, m.g.ellipsis)
}

// --- board ---

func (m *Model) folded() bool {
	return (m.w < boardWideWidth) != m.foldToggle
}

func (m *Model) renderBoard(w, h int) []string {
	const foldW = 14
	n := len(task.Statuses)
	foldedCols := map[int]bool{}
	if m.folded() {
		foldedCols[statusRank(task.StatusDone)] = true
		foldedCols[statusRank(task.StatusDeclined)] = true
	}
	open := n - len(foldedCols)
	colW := (w - (n - 1) - foldW*len(foldedCols)) / open
	extra := (w - (n - 1) - foldW*len(foldedCols)) % open
	var cols [][]string
	x := 0
	for i := 0; i < n; i++ {
		cw := colW
		if foldedCols[i] {
			cw = foldW
		} else if extra > 0 && i == 0 {
			cw += extra
		}
		cols = append(cols, m.renderColumn(i, x, cw, h, foldedCols[i]))
		x += cw + width(m.g.vsep)
	}
	return hjoin(sLine.Render(m.g.vsep), cols...)
}

// renderColumn draws board column i with its left edge at screen column x.
func (m *Model) renderColumn(i, x, w, h int, folded bool) []string {
	m.mark(hit{x: x, y: bodyTop, w: w, h: h, kind: hitColumn, col: i})
	status := task.Statuses[i]
	tasks := m.column(i)
	active := i == m.boardCol && !m.detail
	name := m.g.statusGlyph(status) + " " + status
	count := itoa(len(tasks))
	head := " " + statusStyle(status).Render(name)
	head = fit(head, w-width(count)-1, m.g.ellipsis) + sMuted.Render(count) + " "
	if active {
		head = sSel.Render(fit(head, w, m.g.ellipsis))
	}
	rule := sLine.Render(strings.Repeat(m.g.hsep, w))
	if m.dropping(status) {
		// The column a held card would land in, in words as well as colour
		// so it reads under NO_COLOR.
		head = sDrop.Render(fit(stripANSI(head), w, m.g.ellipsis))
		rule = sAccent.Render(fit(" "+m.g.down+" drop: set "+status, w, m.g.ellipsis))
	}
	lines := []string{head, rule}
	if folded {
		lines = append(lines, " "+sFaint.Render("z to unfold"))
		return block(lines, w, h, m.g.ellipsis)
	}
	var cards [][]string
	sel := -1
	for j, t := range tasks {
		if t.ID == m.selID && active {
			sel = j
		}
		cards = append(cards, m.renderCard(t, w, t.ID == m.selID && active))
	}
	avail := h - len(lines)
	start := 0
	if sel >= 0 {
		used := 0
		for j := sel; j >= 0; j-- {
			used += len(cards[j])
			if used > avail {
				start = j + 1
				break
			}
		}
	}
	if start > 0 {
		lines = append(lines, " "+sFaint.Render(m.g.up+" "+itoa(start)+" more"))
	}
	for j := start; j < len(cards); j++ {
		if len(lines)+len(cards[j]) > h {
			lines = append(lines, " "+sFaint.Render(m.g.down+" "+itoa(len(cards)-j)+" more"))
			break
		}
		// The card without the blank line that follows it.
		m.mark(hit{x: x, y: bodyTop + len(lines), w: w, h: len(cards[j]) - 1, kind: hitRow, id: tasks[j].ID, col: i})
		lines = append(lines, cards[j]...)
	}
	if len(tasks) == 0 {
		lines = append(lines, " "+sFaint.Render("empty"))
	}
	return block(lines, w, h, m.g.ellipsis)
}

func (m *Model) renderCard(t *task.Task, w int, selected bool) []string {
	cursor := " "
	if selected {
		cursor = m.g.cursor
	}
	top := sAccent.Render(cursor) + sMuted.Render("#"+t.ID)
	prio := priorityStyle(t.Priority).Render(m.g.priorityGlyph(t.Priority) + " " + t.Priority)
	if width(top)+1+width(prio)+1 > w {
		// A narrow card keeps the whole identifier and drops the word.
		prio = priorityStyle(t.Priority).Render(m.g.priorityGlyph(t.Priority))
	}
	top = fit(top, w-width(prio)-1, m.g.ellipsis) + prio + " "
	titleStyle := sText
	if task.IsTerminal(t.Status) {
		titleStyle = sMuted
	}
	lines := []string{top}
	title := wrap(t.Title, w-3)
	if len(title) > 2 {
		title = title[:2]
		title[1] = truncatePlain(title[1], w-4, "") + m.g.ellipsis
	}
	for _, l := range title {
		lines = append(lines, "  "+highlight(l, m.q.Text, titleStyle))
	}
	tags := make([]string, len(t.Tags))
	for i, tag := range t.Tags {
		tags[i] = "#" + tag
	}
	who := ""
	if t.Assignee != "" {
		who = "@" + t.Assignee
	}
	if len(tags) > 0 || who != "" {
		lines = append(lines, "  "+sMuted.Render(fit(strings.Join(tags, " "), w-width(who)-4, m.g.ellipsis))+" "+sMuted.Render(who))
	}
	for i := range lines {
		lines[i] = fit(lines[i], w, m.g.ellipsis)
		if selected {
			lines[i] = sSel.Render(lines[i])
		}
	}
	return append(lines, "")
}

// --- toasts ---

func (m *Model) renderToasts(lines []string) []string {
	if len(m.toasts) == 0 {
		return lines
	}
	tw := m.w / 2
	if tw > 64 {
		tw = 64
	}
	row := len(lines) - 1 - len(m.toasts)
	for _, t := range m.toasts {
		st := sText
		switch t.kind {
		case toastErr:
			st = sError
		case toastOK:
			st = sOK
		case toastInfo:
			st = sInfo
		case toastWarn:
			st = sAccent
		}
		box := sSel.Render(" " + st.Render(fit(t.text, tw-2, m.g.ellipsis)) + " ")
		lines = overlay(lines, []string{box}, m.w-tw-1, row)
		row++
	}
	return lines
}
