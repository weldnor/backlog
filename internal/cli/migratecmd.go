package cli

import (
	"fmt"

	"github.com/weldnor/backlog/internal/migrate"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// MigrateView is the JSON shape of `backlog migrate`.
type MigrateView struct {
	FromVersion    int              `json:"fromVersion"`
	ToVersion      int              `json:"toVersion"`
	Changed        bool             `json:"changed"`
	Renamed        []MigrateRenamed `json:"renamed"`
	LinksRewritten int              `json:"linksRewritten"`
}

// MigrateRenamed is one task that received a random identifier.
type MigrateRenamed struct {
	Old   string `json:"old"`
	New   string `json:"new"`
	Title string `json:"title"`
}

// runMigrate upgrades the backlog to the current repository format. It is the
// only command that does: every other command keeps working on an older
// backlog and warns about it, so the rewrite of every task file lands when
// someone chooses to run it, in a commit of its own.
func runMigrate(env Env, args []string) error {
	fs := newFlagSet("migrate")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usagef("unexpected argument %q", fs.Arg(0))
	}
	st, err := store.Discover(env.Dir)
	if err != nil {
		return err
	}
	res, err := migrate.Run(st)
	if err != nil {
		return err
	}

	if *asJSON {
		v := MigrateView{
			FromVersion:    res.FromVersion,
			ToVersion:      res.ToVersion,
			Changed:        res.Changed(),
			Renamed:        []MigrateRenamed{},
			LinksRewritten: res.LinksRewritten,
		}
		for _, r := range res.Renamed {
			v.Renamed = append(v.Renamed, MigrateRenamed{Old: r.Old, New: r.New, Title: r.Title})
		}
		return writeJSON(env.Stdout, v)
	}

	if !res.Changed() {
		fmt.Fprintf(env.Stdout, "backlog is up to date (format version %d)\n", res.ToVersion)
		return nil
	}
	for _, r := range res.Renamed {
		fmt.Fprintf(env.Stdout, "%s -> %s  %s\n", task.DisplayID(r.Old), r.New, r.Title)
	}
	fmt.Fprintf(env.Stdout, "migrated format version %d -> %d: %d task(s) renamed, %d link(s) rewritten\n",
		res.FromVersion, res.ToVersion, len(res.Renamed), res.LinksRewritten)
	return nil
}

// warnOldFormat prints a warning when the backlog still needs `backlog
// migrate`: it is an older format, or it is current but holds tasks with
// sequential numbers, as happens when a branch that predates the migration
// is merged after it. Like the old-layout warning, it never fails the
// command, and a failure to look is left for the command itself to report.
func warnOldFormat(env Env, st *store.Store) {
	version, legacy, err := migrate.Status(st)
	if err != nil {
		return
	}
	switch {
	case version > store.RepoVersion:
		fmt.Fprintf(env.Stderr,
			"backlog: warning: this backlog is format version %d, newer than this build understands (%d); upgrade backlog.\n",
			version, store.RepoVersion)
	case version < store.RepoVersion && legacy > 0:
		fmt.Fprintf(env.Stderr,
			"backlog: warning: this backlog numbers its %d task(s) sequentially, which clashes when tasks are added on parallel branches. "+
				"Run 'backlog migrate' to give them random identifiers.\n", legacy)
	case version < store.RepoVersion:
		fmt.Fprintf(env.Stderr,
			"backlog: warning: this backlog is format version %d; run 'backlog migrate' to upgrade it to %d.\n",
			version, store.RepoVersion)
	case legacy > 0:
		fmt.Fprintf(env.Stderr,
			"backlog: warning: %d task(s) still carry a sequential number, likely from a branch older than the migration. "+
				"Run 'backlog migrate' to give them random identifiers.\n", legacy)
	}
}
