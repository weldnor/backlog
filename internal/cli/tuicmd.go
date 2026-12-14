package cli

import (
	"errors"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/tui"
)

// errNotTerminal is the refusal when there is no terminal to draw on.
var errNotTerminal = errors.New("needs an interactive terminal: standard input and output must both be a terminal")

// terminalOut returns env's standard output as a file when both it and
// standard input are a terminal, the only place the TUI can be drawn.
func terminalOut(env Env) (*os.File, bool) {
	out, ok := env.Stdout.(*os.File)
	if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return nil, false
	}
	return out, true
}

// opensTUIByDefault reports whether a bare 'backlog' opens the TUI: only for a
// person at a terminal inside a backlog. Anywhere else — an agent, a pipe, a
// directory with no backlog yet — it prints the help as before.
func opensTUIByDefault(env Env) bool {
	if _, ok := terminalOut(env); !ok {
		return false
	}
	_, err := store.Discover(env.Dir)
	return !errors.Is(err, store.ErrNotFound)
}

func runTUI(env Env, args []string) error {
	fs := newFlagSet("tui")
	var (
		view    = fs.String("view", "list", "the view to open: list or board")
		filter  = fs.String("filter", "", `a filter to start with, e.g. ">open #webui !high"`)
		ascii   = fs.Bool("ascii", false, "draw statuses and priorities with ASCII characters only")
		noMouse = fs.Bool("no-mouse", false, "leave the mouse to the terminal, so its own text selection works")
	)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *view != "list" && *view != "board" {
		return usagef("unknown view %q, expected list or board", *view)
	}
	if fs.NArg() > 1 {
		return usagef("unexpected argument %q", fs.Arg(1))
	}
	id := ""
	if fs.NArg() == 1 {
		n, err := parseID(fs.Arg(0))
		if err != nil {
			return err
		}
		id = n
	}

	// Everything that can fail is checked here, before the screen is taken
	// over, so the diagnostic lands on a normal terminal.
	st, err := openStore(env)
	if err != nil {
		return err
	}
	if id != "" {
		if _, err := st.Find(id); err != nil {
			return err
		}
	}
	out, ok := terminalOut(env)
	if !ok {
		return errNotTerminal
	}

	m, err := tui.New(st, tui.Options{View: *view, Filter: *filter, ASCII: *ascii, NoMouse: *noMouse, ID: id, Version: Version})
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(out)).Run()
	return err
}
