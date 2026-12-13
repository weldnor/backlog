package tui

import (
	"regexp"
	"strings"
	"testing"
)

// No key may mean two things in one mode, and there is no undo key at all.
func TestKeymapHasNoConflicts(t *testing.T) {
	for md, bs := range keymap {
		seen := map[string]action{}
		for _, b := range bs {
			if len(b.keys) == 0 || b.help == "" {
				t.Errorf("%s: binding for %q has no keys or no help", md, b.action)
			}
			for _, k := range b.keys {
				if prev, ok := seen[k]; ok {
					t.Errorf("%s: %q is bound to both %q and %q", md, k, prev, b.action)
				}
				seen[k] = b.action
				if k == "u" {
					t.Errorf("%s: u is bound (to %q); there is no undo and u must stay unbound", md, b.action)
				}
			}
			if strings.Contains(strings.ToLower(b.help+" "+string(b.action)), "undo") {
				t.Errorf("%s: binding %q mentions undo", md, b.action)
			}
		}
	}
}

// The status picker's digits exist only inside the picker.
func TestDigitsOnlyInPickers(t *testing.T) {
	for _, md := range []mode{modeList, modeBoard, modeDetail} {
		for _, d := range "123456789" {
			if act, ok := lookup(md, string(d)); ok {
				t.Errorf("%s: digit %c is bound to %q", md, d, act)
			}
		}
	}
}

func TestEveryModeIsInTheHelp(t *testing.T) {
	listed := map[mode]bool{}
	for _, md := range helpModes {
		listed[md] = true
	}
	for md := range keymap {
		if !listed[md] {
			t.Errorf("mode %q has keys but is missing from the help overlay", md)
		}
	}
}

// helpText is everything the help overlay shows, scrolled through to the end.
func helpText(h *harness) string {
	h.press("?")
	var all strings.Builder
	for i := 0; i < 200; i++ {
		s := h.screen()
		all.WriteString(s + "\n")
		if !strings.Contains(s, "j/k scroll") || regexp.MustCompile(`lines \d+-(\d+) of (\d+)`).FindStringSubmatch(s) == nil {
			break
		}
		m := regexp.MustCompile(`lines \d+-(\d+) of (\d+)`).FindStringSubmatch(s)
		if m[1] == m[2] {
			break
		}
		h.press("j")
	}
	return all.String()
}

func TestHelpListsEveryKey(t *testing.T) {
	for _, size := range [][2]int{{200, 200}, {150, 45}, {80, 24}} {
		h := newHarness(t, size[0], size[1], Options{})
		text := helpText(h)
		for md, bs := range keymap {
			for _, b := range bs {
				if md != modeList && inList(b) {
					continue // shown once, under the list
				}
				re := regexp.MustCompile(regexp.QuoteMeta(b.shown()) + ` +` + regexp.QuoteMeta(b.help))
				if !re.MatchString(text) {
					t.Errorf("%dx%d: help does not list %s: %s %s", size[0], size[1], md, b.shown(), b.help)
				}
			}
		}
		if !strings.Contains(text, "There is no undo") {
			t.Errorf("%dx%d: help does not reach its last line", size[0], size[1])
		}
		if regexp.MustCompile(`(?m)^\W*\S+ +undo`).MatchString(text) {
			t.Errorf("%dx%d: help lists an undo command", size[0], size[1])
		}
		h.press("esc")
		if h.m.overlay != "" {
			t.Errorf("%dx%d: esc left the help open", size[0], size[1])
		}
	}
}
