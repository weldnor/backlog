// Package migrate upgrades a backlog to the current repository format.
//
// It is run explicitly, by `backlog migrate`, never as a side effect of
// another command: a migration rewrites every task file at once, and a change
// that large should land in its own commit that someone chose to make. Until
// it runs, an older backlog keeps working and every command warns about it.
package migrate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// journalFile records the identifiers a migration has handed out before it
// writes any task, so that a run interrupted half way and started again
// gives every remaining task the identifier the links already written point
// to. It is removed once the run completes.
const journalFile = ".migrate-ids.yaml"

// Renamed is one task that received a random identifier.
type Renamed struct {
	Old   string // the legacy number, canonical
	New   string
	Title string
}

// Result describes what a run did.
type Result struct {
	FromVersion int
	ToVersion   int
	Renamed     []Renamed
	// LinksRewritten counts links, across every task, that pointed at a
	// legacy number and now point at the random identifier that replaced it.
	LinksRewritten int
}

// Changed reports whether the run wrote anything.
func (r Result) Changed() bool {
	return r.FromVersion != r.ToVersion || len(r.Renamed) > 0 || r.LinksRewritten > 0
}

// Status reports what a migration would have to do, without doing it: the
// backlog's recorded version and the number of tasks still carrying a legacy
// number. A backlog can be at the current version and still hold such tasks,
// when a branch that predates the migration was merged after it.
func Status(st *store.Store) (version int, legacy int, err error) {
	cfg, err := st.ReadConfig()
	if err != nil {
		return 0, 0, err
	}
	used, err := st.UsedIDs()
	if err != nil {
		return 0, 0, err
	}
	for id := range used {
		if task.IsLegacyID(id) {
			legacy++
		}
	}
	return cfg.Version, legacy, nil
}

// Run upgrades the backlog at st to store.RepoVersion. It is idempotent: on a
// backlog that is already current and holds no legacy numbers it writes
// nothing.
//
// The upgrade to random identifiers gives every task that still carries a
// sequential number a fresh random identifier, renames its file, records the
// old number under metadata.legacy-id, and rewrites every link that named the
// old number. Prose in titles and descriptions is left alone: a "#7" written
// there is text, not a reference the tool can tell apart from any other
// number. Hooks do not run: a migration changes no task's meaning.
//
// It refuses, writing nothing, when the backlog holds a file it cannot parse
// or a number that does not name exactly one task, since a link to such a
// number cannot be rewritten without guessing which task it meant.
func Run(st *store.Store) (Result, error) {
	cfg, err := st.ReadConfig()
	if err != nil {
		return Result{}, err
	}
	if cfg.Version > store.RepoVersion {
		return Result{}, fmt.Errorf("this backlog is format version %d, newer than this build of backlog understands (%d); upgrade backlog",
			cfg.Version, store.RepoVersion)
	}
	res := Result{FromVersion: cfg.Version, ToVersion: store.RepoVersion}

	entries, err := st.Entries()
	if err != nil {
		return Result{}, err
	}
	var problems []string
	var tasks []*task.Task
	for _, e := range entries {
		rel := relPath(st, e.Path)
		switch {
		case e.Err != nil:
			problems = append(problems, fmt.Sprintf("%s cannot be read: %v", rel, e.Err))
		case e.Task.ID == "":
			problems = append(problems, fmt.Sprintf("%s has no identifier", rel))
		default:
			tasks = append(tasks, e.Task)
		}
	}

	// Which task each legacy number names: one still carrying it as its
	// identifier, or one that was migrated away from it earlier.
	owners := map[string][]*task.Task{}
	for _, t := range tasks {
		if task.IsLegacyID(t.ID) {
			owners[t.ID] = append(owners[t.ID], t)
		}
		if t.Meta.LegacyID != "" && t.Meta.LegacyID != t.ID {
			owners[t.Meta.LegacyID] = append(owners[t.Meta.LegacyID], t)
		}
	}
	for _, num := range sortedKeys(owners) {
		if ts := owners[num]; len(ts) > 1 {
			files := make([]string, 0, len(ts))
			for _, t := range ts {
				files = append(files, relPath(st, t.Path))
			}
			problems = append(problems, fmt.Sprintf("number %s names more than one task (%s); give all but one of them another identifier first",
				num, strings.Join(files, ", ")))
		}
	}
	if len(problems) > 0 {
		return Result{}, &RefusedError{Problems: problems}
	}

	journal, err := readJournal(st)
	if err != nil {
		return Result{}, err
	}
	used := map[string]bool{}
	for _, t := range tasks {
		used[t.ID] = true
	}
	for _, id := range journal {
		used[id] = true
	}

	// Assign every identifier before writing any file, and record the whole
	// assignment first, so that an interrupted run resumes with it.
	target := map[string]string{} // legacy number -> random identifier
	var renaming []*task.Task
	for _, t := range tasks {
		if !task.IsLegacyID(t.ID) {
			if t.Meta.LegacyID != "" {
				target[t.Meta.LegacyID] = t.ID
			}
			continue
		}
		id, ok := journal[t.ID]
		if !ok {
			id = freshID(used)
		}
		target[t.ID] = id
		renaming = append(renaming, t)
	}
	if len(renaming) > 0 {
		pending := map[string]string{}
		for _, t := range renaming {
			pending[t.ID] = target[t.ID]
		}
		if err := writeJournal(st, pending); err != nil {
			return Result{}, err
		}
	}

	for _, t := range tasks {
		changed := false
		if task.IsLegacyID(t.ID) {
			old := t.ID
			t.ID = target[old]
			t.Meta.LegacyID = old
			res.Renamed = append(res.Renamed, Renamed{Old: old, New: t.ID, Title: t.Title})
			changed = true
		}
		for i, l := range t.Links {
			if !task.IsLegacyID(l.ID) {
				continue
			}
			if id, ok := target[l.ID]; ok {
				t.Links[i].ID = id
				res.LinksRewritten++
				changed = true
			}
		}
		if !changed {
			continue
		}
		t.Links = task.NormalizeLinks(t.Links)
		if err := st.Save(t); err != nil {
			return res, err
		}
	}

	if !cfg.Present || cfg.Version != store.RepoVersion {
		if err := st.WriteConfig(store.RepoVersion); err != nil {
			return res, err
		}
	}
	if err := os.Remove(journalPath(st)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	sort.Slice(res.Renamed, func(i, j int) bool {
		return task.CompareIDs(res.Renamed[i].Old, res.Renamed[j].Old) < 0
	})
	return res, nil
}

// RefusedError reports why a migration wrote nothing.
type RefusedError struct {
	Problems []string
}

func (e *RefusedError) Error() string {
	return "migration refused, nothing was changed:\n  " + strings.Join(e.Problems, "\n  ")
}

func freshID(used map[string]bool) string {
	for {
		id := task.NewID()
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

func journalPath(st *store.Store) string { return filepath.Join(st.Root, journalFile) }

func readJournal(st *store.Store) (map[string]string, error) {
	data, err := os.ReadFile(journalPath(st))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	raw := map[string]string{}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s/%s, left by an interrupted migration, is not valid YAML: %w", store.DirName, journalFile, err)
	}
	out := map[string]string{}
	for k, v := range raw {
		old, ok1 := task.NormalizeID(k)
		id, ok2 := task.NormalizeID(v)
		if ok1 && ok2 && task.IsLegacyID(old) && !task.IsLegacyID(id) {
			out[old] = id
		}
	}
	return out, nil
}

func writeJournal(st *store.Store, m map[string]string) error {
	var b strings.Builder
	b.WriteString("# Identifiers handed out by a backlog migration that has not finished.\n")
	b.WriteString("# Run 'backlog migrate' again to complete it.\n")
	for _, k := range sortedKeys(m) {
		fmt.Fprintf(&b, "%q: %s\n", k, m[k])
	}
	return store.WriteFileAtomic(journalPath(st), []byte(b.String()))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return task.CompareIDs(keys[i], keys[j]) < 0 })
	return keys
}

func relPath(st *store.Store, p string) string {
	if rel, err := filepath.Rel(st.Project, p); err == nil {
		return filepath.ToSlash(rel)
	}
	return p
}
