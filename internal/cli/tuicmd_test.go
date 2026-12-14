package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every refusal of `backlog tui` happens before the screen is taken over:
// non-zero exit, a diagnostic on stderr, nothing on stdout.
func TestTUIRefusals(t *testing.T) {
	t.Run("no backlog", func(t *testing.T) {
		h := newHarness(t)
		code, stdout, stderr := h.run("tui")
		if code == 0 || stdout != "" || !strings.Contains(stderr, "no backlog found") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	t.Run("unknown task", func(t *testing.T) {
		h := newHarness(t)
		h.initBacklog()
		code, stdout, stderr := h.run("tui", "t0999")
		if code == 0 || stdout != "" || !strings.Contains(stderr, "no such task: t0999") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	t.Run("not a terminal: a pipe", func(t *testing.T) {
		h := newHarness(t)
		h.initBacklog()
		code, stdout, stderr := h.run("tui")
		if code == 0 || stdout != "" || !strings.Contains(stderr, "needs an interactive terminal") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	t.Run("not a terminal: a file", func(t *testing.T) {
		h := newHarness(t)
		h.initBacklog()
		f, err := os.Create(filepath.Join(t.TempDir(), "out"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var stderr bytes.Buffer
		code := Run(Env{Stdout: f, Stderr: &stderr, Dir: h.dir}, []string{"tui"})
		info, _ := f.Stat()
		if code == 0 || info.Size() != 0 || !strings.Contains(stderr.String(), "needs an interactive terminal") {
			t.Errorf("exit %d, %d bytes written, stderr %q", code, info.Size(), stderr.String())
		}
	})
	t.Run("launch flags are accepted", func(t *testing.T) {
		h := newHarness(t)
		h.initBacklog()
		code, stdout, stderr := h.run("tui", "--no-mouse", "--ascii", "--view", "board")
		if code == 0 || stdout != "" || !strings.Contains(stderr, "needs an interactive terminal") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	t.Run("bad view", func(t *testing.T) {
		h := newHarness(t)
		h.initBacklog()
		code, stdout, stderr := h.run("tui", "--view", "grid")
		if code != 2 || stdout != "" || !strings.Contains(stderr, "unknown view") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
}

// A bare 'backlog' opens the TUI only at a terminal; an agent or a pipe
// running it inside a backlog still gets the help, not a refusal.
func TestBareBacklogPrintsHelpWithoutATerminal(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	code, stdout, stderr := h.run()
	if code != 0 || stderr != "" || !strings.Contains(stdout, "Usage:") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
