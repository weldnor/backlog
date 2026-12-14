package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// scope holds the selection list and search share, so that the two commands
// answer questions about the same set of tasks in the same way.
type scope struct {
	// status is a single status a list subcommand narrowed to, or "" for
	// every status. Search never sets it: a finding that has already been
	// recorded must be found whatever status its task is in.
	status string
	tags   stringList
	// priorities is bound by list alone. Search answers whether a finding has
	// already been recorded, which is a question about content: letting a
	// severity filter narrow it would let a duplicate hide behind the filter.
	priorities stringList
	// assignee is bound by list alone, for the same reason priorities is: who
	// a finding is assigned to is workflow state, not content a duplicate
	// check should be able to hide behind.
	assignee string
}

func (s *scope) register(fs *flag.FlagSet) {
	fs.Var(&s.tags, "tag", "only tasks carrying this tag (repeatable; all must match)")
}

// registerPriority binds the priority filter. It is separate from register
// because only list offers it.
func (s *scope) registerPriority(fs *flag.FlagSet) {
	fs.Var(&s.priorities, "priority", "only tasks with this priority (repeatable; any may match)")
}

// registerAssignee binds the assignee filter, matched case-insensitively.
// It is separate from register because only list offers it.
func (s *scope) registerAssignee(fs *flag.FlagSet) {
	fs.StringVar(&s.assignee, "assignee", "", "only tasks assigned to this person")
}

// selectedPriorities returns the priorities in scope, or nil when the filter
// was not used and every priority is in scope.
func (s *scope) selectedPriorities() (map[string]bool, error) {
	if len(s.priorities) == 0 {
		return nil, nil
	}
	out := map[string]bool{}
	for _, v := range s.priorities {
		v = strings.ToLower(strings.TrimSpace(v))
		if !task.ValidPriority(v) {
			return nil, usagef("unknown priority %q, expected one of %s", v, strings.Join(task.Priorities, ", "))
		}
		out[v] = true
	}
	return out, nil
}

// selected returns the statuses in scope: the one a list subcommand narrowed
// to, or all five.
func (s *scope) selected() map[string]bool {
	out := map[string]bool{}
	if s.status != "" {
		out[s.status] = true
		return out
	}
	for _, v := range task.Statuses {
		out[v] = true
	}
	return out
}

// apply reads the store and returns the matching tasks in ascending identifier
// order, which is the deterministic order every listing uses.
func (s *scope) apply(st *store.Store) ([]*task.Task, error) {
	statuses := s.selected()
	priorities, err := s.selectedPriorities()
	if err != nil {
		return nil, err
	}
	all, err := st.Tasks()
	if err != nil {
		return nil, err
	}
	var out []*task.Task
	for _, t := range all {
		if !statuses[t.Status] {
			continue
		}
		if priorities != nil && !priorities[t.Priority] {
			continue
		}
		if !hasAllTags(t, s.tags) {
			continue
		}
		if s.assignee != "" && !strings.EqualFold(t.Assignee, s.assignee) {
			continue
		}
		out = append(out, t)
	}
	task.SortByCreated(out)
	return out, nil
}

func hasAllTags(t *task.Task, tags []string) bool {
	for _, tag := range tags {
		if !t.HasTag(tag) {
			return false
		}
	}
	return true
}

// openStore finds the backlog and warns on stderr if any task files still lie
// in the old flat layout, or if the backlog needs `backlog migrate`. The warning never fails the
// command: old-layout tasks are still read and written, and the first write
// to one moves it into its status folder.
func openStore(env Env) (*store.Store, error) {
	st, err := store.Discover(env.Dir)
	if err != nil {
		return nil, err
	}
	warnLegacyLayout(env, st)
	warnOldFormat(env, st)
	return st, nil
}

// warnLegacyLayout prints the old-layout warning when there is something to
// warn about. A failure to look is not worth reporting here: the command
// itself will run into it and say so.
func warnLegacyLayout(env Env, st *store.Store) {
	files, err := st.LegacyFiles()
	if err != nil || len(files) == 0 {
		return
	}
	fmt.Fprintf(env.Stderr,
		"backlog: warning: %d task file(s) use the old layout, directly in %s/%s/; "+
			"tasks now live in a folder per status. Run 'backlog validate --fix' to move them.\n",
		len(files), store.DirName, store.TasksDir)
}
