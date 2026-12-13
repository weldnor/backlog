package cli

import (
	"fmt"
	"strings"

	"github.com/weldnor/backlog/internal/ops"
)

// runTag dispatches the two tag-maintenance subcommands. A tag lives only as
// text repeated on every task that carries it, so a typo made once at capture
// time is otherwise fixed one task at a time by hand; `tag rm` and
// `tag rename` do it across the whole backlog in one call.
func runTag(env Env, args []string) error {
	if len(args) == 0 {
		return usagef("usage: backlog tag rm <name> | backlog tag rename <old> <new>")
	}
	switch args[0] {
	case "-h", "--help":
		return usagef("usage: backlog tag rm <name> | backlog tag rename <old> <new>")
	case "rm":
		return runTagRm(env, args[1:])
	case "rename":
		return runTagRename(env, args[1:])
	default:
		return usagef("unknown subcommand %q, expected rm or rename", args[0])
	}
}

func runTagRm(env Env, args []string) error {
	fs := newFlagSet("tag rm")
	asJSON := fs.Bool("json", false, "print the changed tasks as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return usagef("a tag name is required")
	}
	if len(rest) > 1 {
		return usagef("unexpected argument %q", rest[1])
	}
	name := rest[0]
	if strings.TrimSpace(name) == "" {
		return usagef("a tag name is required")
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	changed, err := ops.TagRemove(st, env.Stderr, name)
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, views(changed))
	}
	fmt.Fprintf(env.Stdout, "removed tag %q from %d task(s)\n", name, len(changed))
	for _, t := range changed {
		fmt.Fprintln(env.Stdout, "  "+taskLine(t))
	}
	return nil
}

func runTagRename(env Env, args []string) error {
	fs := newFlagSet("tag rename")
	asJSON := fs.Bool("json", false, "print the changed tasks as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) < 2 {
		return usagef("an old and a new tag name are required")
	}
	if len(rest) > 2 {
		return usagef("unexpected argument %q", rest[2])
	}
	oldName, newName := rest[0], rest[1]
	if strings.TrimSpace(oldName) == "" || strings.TrimSpace(newName) == "" {
		return usagef("a tag name may not be empty")
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	changed, err := ops.TagRename(st, env.Stderr, oldName, newName)
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, views(changed))
	}
	fmt.Fprintf(env.Stdout, "renamed tag %q to %q on %d task(s)\n", oldName, newName, len(changed))
	for _, t := range changed {
		fmt.Fprintln(env.Stdout, "  "+taskLine(t))
	}
	return nil
}
