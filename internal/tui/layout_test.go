package tui

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

// runProgram runs m in a real Bubble Tea program at w × h, sends keys, quits,
// and returns the final model and everything the program wrote.
func runProgram(t *testing.T, m *Model, w, h int, keys []string, progOpts ...tea.ProgramOption) (*Model, []byte) {
	t.Helper()
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h), teatest.WithProgramOptions(progOpts...))
	for _, k := range keys {
		tm.Send(keyMsg(k))
	}
	tm.Send(keyMsg("q"))
	final := tm.FinalModel(t, teatest.WithFinalTimeout(10*time.Second)).(*Model)
	out, err := io.ReadAll(tm.FinalOutput(t))
	if err != nil {
		t.Fatal(err)
	}
	return final, out
}

// snapshot runs the program and compares the final screen, escapes removed,
// with testdata/<test name>.golden; run with -update to rewrite.
func snapshot(t *testing.T, h *harness, w, ht int, keys ...string) {
	t.Helper()
	final, _ := runProgram(t, h.m, w, ht, keys)
	h.m = final
	golden.RequireEqual(t, h.screen())
}

func TestLayout(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		want []string // what this size shows
		not  []string // and what it does not
	}{
		{"150x45", 150, 45, []string{"STATUS", "PRIORITY", "TAGS", "assignee"}, nil},
		{"120x40", 120, 40, []string{"assignee"}, []string{"STATUS"}},
		{"80x24", 80, 24, []string{"Watcher misses renames"}, []string{"STATUS", "assignee"}},
		{"70x20", 70, 20, []string{"too small"}, []string{"Watcher"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.w, tc.h, Options{})
			snapshot(t, h, tc.w, tc.h)
			s := h.screen()
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("screen lacks %q", w)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(s, w) {
					t.Errorf("screen shows %q", w)
				}
			}
		})
	}
}

// Every line of every layout is exactly as wide as the terminal, or the
// panes would drift when the terminal redraws.
func TestLayoutFillsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{150, 45}, {120, 40}, {100, 30}, {99, 30}, {80, 24}} {
		for _, view := range []string{"list", "board"} {
			h := newHarness(t, size[0], size[1], Options{View: view})
			lines := strings.Split(h.m.render(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%s %dx%d: %d lines", view, size[0], size[1], len(lines))
			}
			for i, l := range lines {
				if width(l) != size[0] {
					t.Errorf("%s %dx%d: line %d is %d wide: %q", view, size[0], size[1], i, width(l), stripANSI(l))
				}
			}
		}
	}
}

func TestSidebarToggle(t *testing.T) {
	h := newHarness(t, 120, 40, Options{})
	if strings.Contains(h.screen(), "STATUS") {
		t.Fatal("sidebar shown at 120 columns before \\")
	}
	h.press("\\")
	if !strings.Contains(h.screen(), "STATUS") {
		t.Error("\\ did not show the sidebar at 120 columns")
	}
}

func TestResizing(t *testing.T) {
	h := newHarness(t, 90, 30, Options{})
	if strings.Contains(h.screen(), "STATUS") || strings.Contains(h.screen(), "assignee") {
		t.Fatal("90 columns shows more than the list")
	}
	h.m.Update(tea.WindowSizeMsg{Width: 150, Height: 45})
	s := h.screen()
	if !strings.Contains(s, "STATUS") || !strings.Contains(s, "assignee") {
		t.Errorf("widening to 150 did not bring the sidebar and preview:\n%s", s)
	}
}

var sgr = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// colourSequence is the first select-graphic-rendition sequence in out that
// sets a foreground or background colour, or "".
func colourSequence(out []byte) string {
	for _, m := range sgr.FindAllSubmatch(out, -1) {
		for _, p := range strings.FieldsFunc(string(m[1]), func(r rune) bool { return r == ';' || r == ':' }) {
			n, _ := strconv.Atoi(p)
			if (n >= 30 && n <= 49 && n != 39 && n != 49) || (n >= 90 && n <= 107) {
				return string(m[0])
			}
		}
	}
	return ""
}

func TestNoColor(t *testing.T) {
	// TTY_FORCE makes the output buffer count as a terminal; NO_COLOR is
	// only consulted for a terminal, and a real TUI always has one.
	colourful := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TTY_FORCE=1"}

	h := newHarness(t, 150, 45, Options{})
	_, out := runProgram(t, h.m, 150, 45, nil, tea.WithEnvironment(colourful))
	if colourSequence(out) == "" {
		t.Fatal("no colour even without NO_COLOR: the test proves nothing")
	}

	h = newHarness(t, 150, 45, Options{})
	_, out = runProgram(t, h.m, 150, 45, nil, tea.WithEnvironment(append(colourful, "NO_COLOR=1")))
	if seq := colourSequence(out); seq != "" {
		t.Errorf("NO_COLOR output has a colour sequence: %q", seq)
	}
	for _, g := range defaultGlyphs.status {
		if !bytes.Contains(out, []byte(g)) {
			t.Errorf("NO_COLOR output lacks status glyph %q", g)
		}
	}
}

func TestGlyphSetsAreDistinct(t *testing.T) {
	for name, g := range map[string]glyphs{"default": defaultGlyphs, "ascii": asciiGlyphs} {
		seen := map[string]string{}
		for s, v := range g.status {
			if o, ok := seen[v]; ok {
				t.Errorf("%s: %s and %s share glyph %q", name, s, o, v)
			}
			seen[v] = s
		}
		seen = map[string]string{}
		for p, v := range g.priority {
			if o, ok := seen[v]; ok {
				t.Errorf("%s: %s and %s share glyph %q", name, p, o, v)
			}
			seen[v] = p
		}
	}
}

func TestASCII(t *testing.T) {
	for _, view := range []string{"list", "board"} {
		h := newHarness(t, 150, 45, Options{ASCII: true, View: view})
		h.press("?")
		for _, keys := range [][]string{nil, {"esc", "s"}, {"esc", "a"}} {
			h.press(keys...)
			for i, r := range h.screen() {
				if r > 127 {
					t.Errorf("%s with --ascii draws %q at byte %d after %v", view, r, i, keys)
					break
				}
			}
		}
	}
}
