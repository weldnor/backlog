package cli

import (
	"fmt"
	"strings"

	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
)

// runLink dispatches the two link-maintenance subcommands. Unlike `tag`,
// which acts across the whole backlog, a link is scoped to the one task it is
// recorded on, so `add` and `rm` each touch exactly one file — the same
// operation `edit --link` performs, but incrementally: neither needs the
// caller to already know and restate the task's existing links, which
// matters more here than it does for tags, since two agents adding different
// links to the same task around the same time would otherwise race on a
// full-replacement write.
func runLink(env Env, args []string) error {
	usage := "usage: backlog link add <id> <type> <target-id> | backlog link rm <id> <type> <target-id>"
	if len(args) == 0 {
		return usagef("%s", usage)
	}
	switch args[0] {
	case "-h", "--help":
		return usagef("%s", usage)
	case "add":
		return runLinkAdd(env, args[1:])
	case "rm":
		return runLinkRm(env, args[1:])
	default:
		return usagef("unknown subcommand %q, expected add or rm", args[0])
	}
}

func runLinkAdd(env Env, args []string) error {
	fs := newFlagSet("link add")
	asJSON := fs.Bool("json", false, "print the updated task as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	id, typ, target, err := linkArgs(fs.Args())
	if err != nil {
		return err
	}
	if id == target {
		return usagef("task %s cannot link to itself", id)
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	t, err := ops.LinkAdd(st, env.Stderr, id, task.Link{Type: typ, ID: target})
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	fmt.Fprintf(env.Stdout, "linked %s  %s:%s\n", task.DisplayID(t.ID), typ, target)
	return nil
}

func runLinkRm(env Env, args []string) error {
	fs := newFlagSet("link rm")
	asJSON := fs.Bool("json", false, "print the updated task as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	id, typ, target, err := linkArgs(fs.Args())
	if err != nil {
		return err
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	t, err := ops.LinkRemove(st, env.Stderr, id, task.Link{Type: typ, ID: target})
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	fmt.Fprintf(env.Stdout, "unlinked %s  %s:%s\n", task.DisplayID(t.ID), typ, target)
	return nil
}

// linkArgs parses the positional `<id> <type> <target-id>` shared by add and
// rm.
func linkArgs(args []string) (id string, typ string, target string, err error) {
	if len(args) < 3 {
		return "", "", "", usagef("usage: <id> <type> <target-id>, e.g. k7f3a blocks m2x9c")
	}
	if len(args) > 3 {
		return "", "", "", usagef("unexpected argument %q", args[3])
	}
	id, err = parseID(args[0])
	if err != nil {
		return "", "", "", err
	}
	typ = args[1]
	if !task.ValidLinkType(typ) {
		return "", "", "", usagef("unknown link type %q, expected one of %s", typ, strings.Join(task.LinkTypes, ", "))
	}
	target, err = parseID(args[2])
	if err != nil {
		return "", "", "", err
	}
	return id, typ, target, nil
}
