package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/weldnor/backlog/internal/task"
)

// glyphs is every non-ASCII character the TUI draws, so `--ascii` can swap
// the whole set for terminals (legacy conhost, some fonts) that cannot render
// the default one. Under NO_COLOR the status and priority glyphs carry all
// the meaning colour would, so each one differs from the others in its set.
type glyphs struct {
	status   map[string]string
	priority map[string]string
	unknown  string
	cursor   string
	logo     string
	branch   string
	vsep     string
	hsep     string
	ok       string
	fail     string
	info     string
	warn     string
	reload   string
	arrow    string
	ellipsis string
	dash     string // an empty field
	live     string
	up, down string
	all      string // the sidebar's every-status row
	times    string
	lquote   string
	rquote   string
	// keys spells key labels the default set draws as symbols.
	keys   map[string]string
	border lipgloss.Border
}

var defaultGlyphs = glyphs{
	status: map[string]string{
		task.StatusNew:      "◌",
		task.StatusTodo:     "○",
		task.StatusDoing:    "◐",
		task.StatusDone:     "●",
		task.StatusDeclined: "⊘",
	},
	priority: map[string]string{
		task.PriorityHigh:   "▲",
		task.PriorityMedium: "●",
		task.PriorityLow:    "▽",
	},
	unknown:  "?",
	cursor:   "›",
	logo:     "◆",
	branch:   "⎇",
	vsep:     "│",
	hsep:     "─",
	ok:       "✓",
	fail:     "✕",
	info:     "·",
	warn:     "!",
	reload:   "↻",
	arrow:    "→",
	ellipsis: "…",
	dash:     "—",
	live:     "●",
	up:       "↑",
	down:     "↓",
	all:      "≡",
	times:    "×",
	lquote:   "“",
	rquote:   "”",
	border:   lipgloss.RoundedBorder(),
}

var asciiGlyphs = glyphs{
	status: map[string]string{
		task.StatusNew:      "[n]",
		task.StatusTodo:     "[t]",
		task.StatusDoing:    "[~]",
		task.StatusDone:     "[x]",
		task.StatusDeclined: "[-]",
	},
	priority: map[string]string{
		task.PriorityHigh:   "!!!",
		task.PriorityMedium: "!! ",
		task.PriorityLow:    "!  ",
	},
	unknown:  "[?]",
	cursor:   ">",
	logo:     "*",
	branch:   "@",
	vsep:     "|",
	hsep:     "-",
	ok:       "+",
	fail:     "x",
	info:     "-",
	warn:     "!",
	reload:   "~",
	arrow:    "->",
	ellipsis: "~",
	dash:     "-",
	live:     "*",
	up:       "^",
	down:     "v",
	all:      "=",
	times:    "x",
	lquote:   `"`,
	rquote:   `"`,
	keys:     map[string]string{"⏎": "enter", "↓/↑": "down/up"},
	border: lipgloss.Border{
		Top: "-", Bottom: "-", Left: "|", Right: "|",
		TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+",
	},
}

func (g glyphs) statusGlyph(s string) string {
	if v, ok := g.status[s]; ok {
		return v
	}
	return g.unknown
}

// label is how b's key is drawn in this set.
func (g glyphs) label(b binding) string {
	s := b.shown()
	if v, ok := g.keys[s]; ok {
		return v
	}
	return s
}

func (g glyphs) priorityGlyph(p string) string {
	if v, ok := g.priority[p]; ok {
		return v
	}
	return g.unknown
}
