package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/task"
)

func runAdd(env Env, args []string) error {
	fs := newFlagSet("add")
	var (
		title       = fs.String("title", "", "the task title (may also be given as the first argument)")
		description = fs.String("description", "", "the task description")
		author      = fs.String("author", task.AuthorAgent, "who recorded this task: agent or human")
		priority    = fs.String("priority", task.DefaultPriority, "how severe the finding is: high, medium or low")
		assignee    = fs.String("assignee", "", "who the task is assigned to")
		asJSON      = fs.Bool("json", false, "print the created task as JSON")
		tags        stringList
		files       stringList
		refs        stringList
		linkFlags   stringList
	)
	fs.Var(&tags, "tag", "a tag to attach (repeatable)")
	fs.Var(&files, "file", "a source file the finding concerns (repeatable)")
	fs.Var(&refs, "ref", "a free-form reference to external work (repeatable)")
	fs.Var(&linkFlags, "link", "a link to another task, type:id (repeatable); types: "+strings.Join(task.LinkTypes, ", "))
	if err := parseFlags(fs, args); err != nil {
		return err
	}

	text := *title
	if text == "" {
		text = strings.Join(fs.Args(), " ")
	} else if fs.NArg() > 0 {
		return usagef("unexpected argument %q; the title was already given with --title", fs.Arg(0))
	}
	if strings.TrimSpace(text) == "" {
		return usagef("a title is required")
	}
	if *author != task.AuthorAgent && *author != task.AuthorHuman {
		return usagef("--author must be %s or %s", task.AuthorAgent, task.AuthorHuman)
	}
	if !task.ValidPriority(*priority) {
		return usagef("unknown priority %q, expected one of %s", *priority, strings.Join(task.Priorities, ", "))
	}
	links, err := parseLinks(linkFlags)
	if err != nil {
		return err
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}

	t, err := ops.Add(st, env.Stderr, ops.AddRequest{
		Title:       text,
		Description: *description,
		Tags:        tags,
		Files:       files,
		Refs:        refs,
		Links:       links,
		Author:      *author,
		Priority:    *priority,
		Assignee:    *assignee,
	})
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	fmt.Fprintf(env.Stdout, "created %s  %s\n", task.DisplayID(t.ID), t.Title)
	return nil
}

func runList(env Env, args []string) error {
	fs := newFlagSet("list")
	asJSON := fs.Bool("json", false, "print the tasks as JSON")
	var sc scope
	sc.register(fs)
	sc.registerPriority(fs)
	sc.registerAssignee(fs)

	for _, a := range args {
		if a == "-h" || a == "--help" {
			return usagef("usage: backlog list [new|todo|doing|done|declined] [options]\n"+
				"\n"+
				"With no subcommand, lists tasks in every status. A status subcommand\n"+
				"(new, todo, doing, done, declined) narrows the listing to that one status.\n"+
				"\n%s", usageText(fs))
		}
	}

	// A leading bare word selects one status: `backlog list done`. The five
	// names are a closed set, so a subcommand reads better than a flag and a
	// bare `backlog list` already covers "every status".
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub := args[0]
		if !task.ValidStatus(sub) {
			return usagef("unknown subcommand %q, expected one of %s", sub, strings.Join(task.Statuses, ", "))
		}
		sc.status = sub
		args = args[1:]
	}

	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usagef("unexpected argument %q", fs.Arg(0))
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	tasks, err := sc.apply(st)
	if err != nil {
		return err
	}
	// Severity is what a listing is read for, so it, not the identifier, is
	// the outer ordering. Search keeps its own ranking by where it matched.
	task.SortByPriorityThenCreated(tasks)

	if *asJSON {
		return writeJSON(env.Stdout, views(tasks))
	}
	// An empty result is an answer, not a failure.
	if len(tasks) == 0 {
		fmt.Fprintln(env.Stdout, "no tasks matched")
		return nil
	}
	writeTaskLines(env.Stdout, tasks)
	return nil
}

func runShow(env Env, args []string) error {
	fs := newFlagSet("show")
	asJSON := fs.Bool("json", false, "print the task as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	id, err := singleID(fs.Args())
	if err != nil {
		return err
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	t, err := st.Find(id)
	if err != nil {
		return err
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	writeTaskDetail(env, t)
	return nil
}

func writeTaskDetail(env Env, t *task.Task) {
	w := env.Stdout
	fmt.Fprintf(w, "id       %s\n", task.DisplayID(t.ID))
	if t.Meta.LegacyID != "" {
		fmt.Fprintf(w, "was      %s\n", task.DisplayID(t.Meta.LegacyID))
	}
	fmt.Fprintf(w, "title    %s\n", t.Title)
	fmt.Fprintf(w, "status   %s\n", t.Status)
	fmt.Fprintf(w, "priority %s\n", t.Priority)
	// Only a declined task has one, and the line would be noise on every other.
	if t.Reason != "" {
		fmt.Fprintf(w, "reason   %s\n", t.Reason)
	}
	if t.Assignee != "" {
		fmt.Fprintf(w, "assignee %s\n", t.Assignee)
	}
	if len(t.Tags) > 0 {
		fmt.Fprintf(w, "tags     %s\n", strings.Join(t.Tags, ", "))
	}
	fmt.Fprintf(w, "file     %s\n", filepath.Base(t.Path))
	if t.Meta.Created != "" {
		fmt.Fprintf(w, "created  %s\n", t.Meta.Created)
	}
	if t.Meta.Author != "" {
		fmt.Fprintf(w, "author   %s\n", t.Meta.Author)
	}
	if len(t.Meta.Source.Files) > 0 {
		fmt.Fprintf(w, "source   %s\n", strings.Join(t.Meta.Source.Files, ", "))
	}
	if t.Meta.Source.Branch != "" || t.Meta.Source.Commit != "" {
		fmt.Fprintf(w, "observed %s\n", strings.TrimSpace(t.Meta.Source.Branch+" "+shortCommit(t.Meta.Source.Commit)))
	}
	for _, ref := range t.Meta.Refs {
		fmt.Fprintf(w, "ref      %s\n", ref)
	}
	for _, l := range t.Links {
		fmt.Fprintf(w, "link     %s:%s\n", l.Type, l.ID)
	}
	if body := strings.TrimRight(t.Body, "\n"); body != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, body)
	}
}

func shortCommit(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	return c
}

func runSet(env Env, args []string) error {
	fs := newFlagSet("set")
	var (
		status   = fs.String("status", "", "the new status: todo, doing, done or declined")
		priority = fs.String("priority", "", "the new priority: high, medium or low")
		reason   = fs.String("reason", "", "why the task is being declined; only for status declined")
		asJSON   = fs.Bool("json", false, "print the updated task as JSON")
		refs     stringList
	)
	fs.Var(&refs, "ref", "a free-form reference to attach (repeatable)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}

	rest := fs.Args()
	if len(rest) == 0 {
		return usagef("a task identifier is required")
	}
	id, err := parseID(rest[0])
	if err != nil {
		return err
	}
	rest = rest[1:]
	if len(rest) > 0 {
		if *status != "" {
			return usagef("unexpected argument %q; the status was already given with --status", rest[0])
		}
		*status = rest[0]
		rest = rest[1:]
	}
	if len(rest) > 0 {
		return usagef("unexpected argument %q", rest[0])
	}
	if *status == "" && *priority == "" && *reason == "" && len(refs) == 0 {
		return usagef("nothing to do: supply a status, a --priority, a --reason, a --ref, or any combination")
	}
	if *status != "" && !task.ValidStatus(*status) {
		return usagef("unknown status %q, expected one of %s", *status, strings.Join(task.Statuses, ", "))
	}
	if *priority != "" && !task.ValidPriority(*priority) {
		return usagef("unknown priority %q, expected one of %s", *priority, strings.Join(task.Priorities, ", "))
	}
	// A decline nobody can audit is the state the status exists to eliminate,
	// so the reason is required rather than merely encouraged.
	if *status == task.StatusDeclined && strings.TrimSpace(*reason) == "" {
		return usagef("declining a task requires --reason, so that the decision can be read later")
	}
	if *status != "" && *status != task.StatusDeclined && *reason != "" {
		return usagef("--reason applies only to a %s task", task.StatusDeclined)
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	change := ops.SetChange{Status: *status, Priority: *priority, AddRefs: refs}
	if *reason != "" {
		change.Reason = reason
	}
	t, err := ops.Update(st, env.Stderr, id, ops.Change{Set: &change})
	if err != nil {
		// A reason on its own revises the prose of a decline that already
		// stands; it is not a way to record one without saying so.
		var inv *ops.InvalidError
		if errors.As(err, &inv) && inv.Rule == ops.RuleReasonNotDeclined && inv.Task != nil {
			return usagef("task %s is %s, not %s; --reason applies only to a %s task",
				inv.Task.ID, inv.Task.Status, task.StatusDeclined, task.StatusDeclined)
		}
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	fmt.Fprintf(env.Stdout, "updated %s  %s  (%s)\n", task.DisplayID(t.ID), t.Title, t.Status)
	return nil
}

func runRm(env Env, args []string) error {
	fs := newFlagSet("rm")
	asJSON := fs.Bool("json", false, "print the removed task as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	id, err := singleID(fs.Args())
	if err != nil {
		return err
	}

	st, err := openStore(env)
	if err != nil {
		return err
	}
	t, err := ops.Remove(st, env.Stderr, id)
	if err != nil {
		return opsError(err)
	}

	if *asJSON {
		return writeJSON(env.Stdout, view(t))
	}
	fmt.Fprintf(env.Stdout, "removed %s  %s\n", task.DisplayID(t.ID), t.Title)
	return nil
}

func singleID(args []string) (string, error) {
	if len(args) == 0 {
		return "", usagef("a task identifier is required")
	}
	if len(args) > 1 {
		return "", usagef("unexpected argument %q", args[1])
	}
	return parseID(args[0])
}

func parseID(s string) (string, error) {
	id, ok := task.NormalizeID(strings.TrimLeft(s, "#"))
	if !ok {
		return "", usagef("%q is not a task identifier", s)
	}
	return id, nil
}
