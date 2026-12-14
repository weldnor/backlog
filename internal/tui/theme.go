package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/weldnor/backlog/internal/task"
)

// The palette of the design canvas. Bubble Tea downsamples these to what the
// terminal supports, and drops them entirely under NO_COLOR.
var (
	colText    = lipgloss.Color("#dde1ea")
	colMuted   = lipgloss.Color("#8b93a6")
	colFaint   = lipgloss.Color("#5c6478")
	colAccent  = lipgloss.Color("#f0b45a")
	colSelBg   = lipgloss.Color("#1c2332")
	colLine    = lipgloss.Color("#262c3a")
	colError   = lipgloss.Color("#ff7b72")
	colOK      = lipgloss.Color("#8fd18a")
	colInfo    = lipgloss.Color("#79b8ff")
	colMatchBg = lipgloss.Color("#5a4a2a")
	colMatchFg = lipgloss.Color("#ffd58a")

	statusColor = map[string]color.Color{
		task.StatusNew:      lipgloss.Color("#c4a1ff"),
		task.StatusTodo:     lipgloss.Color("#79b8ff"),
		task.StatusDoing:    lipgloss.Color("#ffa657"),
		task.StatusDone:     lipgloss.Color("#8fd18a"),
		task.StatusDeclined: lipgloss.Color("#8b93a6"),
	}
	priorityColor = map[string]color.Color{
		task.PriorityHigh:   lipgloss.Color("#ff7b72"),
		task.PriorityMedium: lipgloss.Color("#e3c26b"),
		task.PriorityLow:    lipgloss.Color("#79b8ff"),
	}
)

var (
	sText   = lipgloss.NewStyle().Foreground(colText)
	sMuted  = lipgloss.NewStyle().Foreground(colMuted)
	sFaint  = lipgloss.NewStyle().Foreground(colFaint)
	sAccent = lipgloss.NewStyle().Foreground(colAccent)
	sBold   = lipgloss.NewStyle().Bold(true).Foreground(colText)
	sError  = lipgloss.NewStyle().Foreground(colError)
	sOK     = lipgloss.NewStyle().Foreground(colOK)
	sInfo   = lipgloss.NewStyle().Foreground(colInfo)
	sLine   = lipgloss.NewStyle().Foreground(colLine)
	sSel    = lipgloss.NewStyle().Background(colSelBg)
	sMatch  = lipgloss.NewStyle().Background(colMatchBg).Foreground(colMatchFg)
	sKey    = lipgloss.NewStyle().Foreground(colText).Bold(true)
	sMode   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0d1017")).Background(colAccent).Padding(0, 1)
	sDrop   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0d1017")).Background(colAccent)
)

func statusStyle(s string) lipgloss.Style {
	if c, ok := statusColor[s]; ok {
		return lipgloss.NewStyle().Foreground(c)
	}
	return sError
}

func priorityStyle(p string) lipgloss.Style {
	if c, ok := priorityColor[p]; ok {
		return lipgloss.NewStyle().Foreground(c)
	}
	return sError
}

// width is the number of terminal cells s takes, escapes excluded, measured
// the way Lip Gloss measures (so East-Asian-ambiguous glyphs agree).
func width(s string) int { return lipgloss.Width(s) }

// fit truncates or pads s to exactly w cells.
func fit(s string, w int, ellipsis string) string {
	if w <= 0 {
		return ""
	}
	if width(s) > w {
		s = ansi.Truncate(s, w, ellipsis)
	}
	if pad := w - width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// fitRight right-aligns s in w cells.
func fitRight(s string, w int) string {
	if width(s) >= w {
		return ansi.Truncate(s, w, "")
	}
	return strings.Repeat(" ", w-width(s)) + s
}

// block makes lines exactly w wide and h tall.
func block(lines []string, w, h int, ellipsis string) []string {
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = fit(lines[i], w, ellipsis)
		} else {
			out[i] = strings.Repeat(" ", w)
		}
	}
	return out
}

// hjoin places columns of equal height side by side with sep between.
func hjoin(sep string, cols ...[]string) []string {
	if len(cols) == 0 {
		return nil
	}
	out := make([]string, len(cols[0]))
	for i := range out {
		parts := make([]string, len(cols))
		for j, c := range cols {
			parts[j] = c[i]
		}
		out[i] = strings.Join(parts, sep)
	}
	return out
}

// overlay draws box (a block of lines) over base with its top-left corner at
// (x, y), keeping whatever of base lies either side of it.
func overlay(base []string, box []string, x, y int) []string {
	out := append([]string{}, base...)
	for i, line := range box {
		row := y + i
		if row < 0 || row >= len(out) {
			continue
		}
		b := out[row]
		bw := width(b)
		left := ansi.Truncate(b, x, "")
		if pad := x - width(left); pad > 0 {
			left += strings.Repeat(" ", pad)
		}
		right := ""
		if end := x + width(line); end < bw {
			right = ansi.TruncateLeft(b, end, "")
		}
		out[row] = left + line + right
	}
	return out
}

// wrap breaks s into lines of at most w cells, keeping its own line breaks.
func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Split(ansi.Wrap(para, w, ""), "\n")...)
	}
	return out
}

// highlight marks every case-insensitive occurrence of needle in plain text s.
func highlight(s, needle string, base lipgloss.Style) string {
	if needle == "" {
		return base.Render(s)
	}
	lower, ln := strings.ToLower(s), strings.ToLower(needle)
	if len(lower) != len(s) || ln == "" {
		// Case-folding changed the byte length (rare scripts): leave the text
		// unmarked rather than slice it in the wrong place.
		return base.Render(s)
	}
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(lower[i:], ln)
		if j < 0 {
			b.WriteString(base.Render(s[i:]))
			return b.String()
		}
		b.WriteString(base.Render(s[i : i+j]))
		b.WriteString(sMatch.Render(s[i+j : i+j+len(ln)]))
		i += j + len(ln)
	}
}
