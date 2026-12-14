// Package validate checks a backlog for problems.
//
// Hand-editing task files is a supported workflow rather than a hazard, and
// this is what makes it survivable: the parser tolerates deviations, and
// validate is what tells the author about them.
package validate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/weldnor/backlog/internal/skills"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// Finding is one problem found in a backlog.
type Finding struct {
	// File is the path the finding concerns, relative to the project root.
	// It is empty for a finding about the backlog as a whole.
	File     string `json:"file"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	// Repairable reports whether --fix can correct this unambiguously.
	Repairable bool `json:"repairable"`
}

// Report is the outcome of a validation run.
type Report struct {
	Findings []Finding `json:"findings"`
	// Repairs lists what --fix changed, in the order it changed them.
	Repairs  []string `json:"repairs"`
	Errors   int      `json:"errors"`
	Warnings int      `json:"warnings"`
}

// Options controls a validation run.
type Options struct {
	// Fix applies the repairs that have a single unambiguous correction.
	Fix bool
	// Strict treats warnings as errors.
	Strict bool
	// Version is the running binary's version, used for the skill staleness
	// check. An empty version skips that check.
	Version string
}

// OK reports whether the run should be treated as a success.
func (r *Report) OK() bool { return r.Errors == 0 }

// Run validates the backlog, repairing first when asked so that the reported
// findings are the ones that remain.
func Run(st *store.Store, opts Options) (*Report, error) {
	report := &Report{Findings: []Finding{}, Repairs: []string{}}

	if opts.Fix {
		repairs, err := repair(st)
		if err != nil {
			return nil, err
		}
		report.Repairs = repairs
	}

	findings, err := check(st, opts.Version)
	if err != nil {
		return nil, err
	}

	for _, f := range findings {
		if opts.Strict && f.Severity == string(task.SeverityWarning) {
			f.Severity = string(task.SeverityError)
		}
		if f.Severity == string(task.SeverityError) {
			report.Errors++
		} else {
			report.Warnings++
		}
		report.Findings = append(report.Findings, f)
	}
	return report, nil
}

type collector struct {
	project  string
	findings []Finding
}

func (c *collector) add(sev task.Severity, file string, repairable bool, format string, args ...any) {
	c.findings = append(c.findings, Finding{
		File:       file,
		Severity:   string(sev),
		Message:    fmt.Sprintf(format, args...),
		Repairable: repairable,
	})
}

func (c *collector) rel(path string) string {
	r, err := filepath.Rel(c.project, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(r)
}

func check(st *store.Store, version string) ([]Finding, error) {
	c := &collector{project: st.Project}

	checkStructure(c, st)
	if err := checkFormat(c, st); err != nil {
		return nil, err
	}
	if err := checkFiles(c, st); err != nil {
		return nil, err
	}
	if err := checkSkills(c, st, version); err != nil {
		return nil, err
	}

	// Findings are grouped by file so that a person fixing them works through
	// one file at a time; backlog-wide findings come first.
	sort.SliceStable(c.findings, func(i, j int) bool {
		return c.findings[i].File < c.findings[j].File
	})
	return c.findings, nil
}

func checkStructure(c *collector, st *store.Store) {
	info, err := os.Stat(st.TasksPath())
	if err != nil || !info.IsDir() {
		c.add(task.SeverityError, c.rel(st.Root), false, "the %s directory is missing", store.TasksDir)
	}

	strays, err := st.StrayFiles()
	if err != nil {
		return
	}
	for _, p := range strays {
		c.add(task.SeverityWarning, c.rel(p), false,
			"not a task file; task files are named <id>-<slug>.md and live in %s/<status>/", store.TasksDir)
	}
}

// checkFormat reports a backlog that still needs `backlog migrate`: one whose
// config file records an older format version, or one that is current but
// holds tasks numbered sequentially, which is what a branch older than the
// migration brings with it when merged. Neither is repairable by --fix: a
// migration rewrites every task file and is run on purpose, by its own
// command. It also reports a legacy number recorded on more than one
// migrated task, since an old reference to it can no longer be resolved.
func checkFormat(c *collector, st *store.Store) error {
	cfgPath := c.rel(st.ConfigPath())
	cfg, err := st.ReadConfig()
	if err != nil {
		c.add(task.SeverityError, cfgPath, false, "%v", err)
		return nil
	}
	tasks, err := st.Tasks()
	if err != nil {
		return err
	}
	legacy := 0
	byLegacy := map[string][]string{}
	for _, t := range tasks {
		if task.IsLegacyID(t.ID) {
			legacy++
		}
		if t.Meta.LegacyID != "" {
			byLegacy[t.Meta.LegacyID] = append(byLegacy[t.Meta.LegacyID], c.rel(t.Path))
		}
	}
	switch {
	case cfg.Version > store.RepoVersion:
		c.add(task.SeverityError, cfgPath, false,
			"the backlog is format version %d, newer than this build of backlog understands (%d); upgrade backlog", cfg.Version, store.RepoVersion)
	case cfg.Version < store.RepoVersion:
		c.add(task.SeverityWarning, cfgPath, false,
			"the backlog is format version %d and numbers its tasks sequentially, which clashes across branches; run 'backlog migrate' to upgrade it to %d",
			cfg.Version, store.RepoVersion)
	case legacy > 0:
		c.add(task.SeverityWarning, cfgPath, false,
			"%d task(s) carry a sequential number in a backlog that uses random identifiers; run 'backlog migrate' to convert them", legacy)
	}
	for num, files := range byLegacy {
		if len(files) < 2 {
			continue
		}
		sort.Strings(files)
		for _, f := range files {
			c.add(task.SeverityWarning, f, false,
				"metadata.%s %s is recorded on more than one task: %s", task.MetaLegacyID, num, joinOthers(files, f))
		}
	}
	return nil
}

func checkFiles(c *collector, st *store.Store) error {
	entries, err := st.Entries()
	if err != nil {
		return err
	}

	byID := map[string][]string{}
	for _, e := range entries {
		rel := c.rel(e.Path)
		if e.Err != nil {
			c.add(task.SeverityError, rel, false, "%v", e.Err)
			continue
		}
		t := e.Task
		for _, is := range t.Issues {
			c.add(is.Severity, rel, is.Repairable, "%s", is.Message)
		}

		nameID, hasNameID := task.IDFromFileName(e.Name)
		switch {
		case hasNameID && t.ID != "" && nameID != t.ID:
			c.add(task.SeverityError, rel, false,
				"the file name says id %s but the frontmatter says %s", nameID, t.ID)
		case t.ID != "" && e.Name != t.FileName():
			// The identifier is the identity; the slug is allowed to drift when
			// a title is edited by hand, and renaming is unambiguous.
			c.add(task.SeverityWarning, rel, true,
				"the file name no longer matches the title; expected %s", t.FileName())
		}

		checkPlacement(c, e, rel)

		if t.ID != "" {
			byID[t.ID] = append(byID[t.ID], rel)
		}
	}

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return task.CompareIDs(ids[i], ids[j]) < 0 })
	for _, id := range ids {
		files := byID[id]
		if len(files) < 2 {
			continue
		}
		// Renumbering is a judgement call — which task keeps the identifier is
		// not something the tool can decide — so this is never repairable.
		for _, f := range files {
			c.add(task.SeverityError, f, false,
				"identifier %s is used by more than one task: %s", id, joinOthers(files, f))
		}
	}

	checkLinkTargets(c, entries, byID)
	checkLinkReciprocity(c, entries)
	return nil
}

// checkPlacement reports where a task's status comes from when that is not
// simply its folder. A file still lying directly in .backlog/tasks/, the old
// flat layout, has no folder; it is repairable when its status field names
// one. A file in a status folder can only be in the right place, since the
// folder is its status, but it may still carry the status field of the
// previous format: that is repairable too, and when the field disagrees with
// the folder the finding names both, so the disagreement is seen before
// --fix settles it in the folder's favour.
func checkPlacement(c *collector, e store.Entry, rel string) {
	t := e.Task
	if e.Legacy() {
		where := "<status>"
		if task.ValidStatus(t.Status) {
			where = t.Status
		}
		c.add(task.SeverityWarning, rel, task.ValidStatus(t.Status),
			"old file layout: task files now live in a folder per status; expected %s/%s/", store.TasksDir, where)
		return
	}
	if !t.HasStatusField {
		return
	}
	folder := fmt.Sprintf("%s/%s/", store.TasksDir, e.Folder)
	switch {
	case t.StatusFieldValue == e.Folder:
		c.add(task.SeverityWarning, rel, true,
			"the status field is no longer used: the folder %s is the task's status", folder)
	case t.StatusFieldValue == "":
		c.add(task.SeverityWarning, rel, true,
			"the status field is no longer used and is not a string; the file is in %s, so the task's status is %s",
			folder, e.Folder)
	default:
		c.add(task.SeverityWarning, rel, true,
			"the status field says %q but the file is in %s, so the task's status is %s; the folder is what counts",
			t.StatusFieldValue, folder, e.Folder)
	}
}

// checkLinkTargets flags a link whose target id names no task in this
// backlog. It runs only after every file has been read, since whether a
// target exists is a cross-file question a single file's parse cannot
// answer; a self-link and a malformed entry are already caught there.
// Never repairable: whether the id was mistyped or the target was removed on
// purpose is a judgement, not something --fix can guess.
func checkLinkTargets(c *collector, entries []store.Entry, byID map[string][]string) {
	for _, e := range entries {
		if e.Err != nil || e.Task == nil {
			continue
		}
		rel := c.rel(e.Path)
		for _, l := range e.Task.Links {
			if _, ok := byID[l.ID]; !ok {
				c.add(task.SeverityWarning, rel, false,
					"links to task %s (%s) which does not exist", l.ID, l.Type)
			}
		}
	}
}

// reciprocalType returns the link type expected on the other side of a
// paired relationship — blocks/blocked-by and duplicates/duplicated-by each
// name the same fact from opposite ends — and false for a type with no
// counterpart to check, which is only related, since it is symmetric with
// itself and a related link pointing back is exactly what it already looks
// like on the other file.
func reciprocalType(t string) (string, bool) {
	switch t {
	case task.LinkBlocks:
		return task.LinkBlockedBy, true
	case task.LinkBlockedBy:
		return task.LinkBlocks, true
	case task.LinkDuplicates:
		return task.LinkDuplicatedBy, true
	case task.LinkDuplicatedBy:
		return task.LinkDuplicates, true
	case task.LinkRelated:
		return task.LinkRelated, true
	}
	return "", false
}

// checkLinkReciprocity flags a link whose target exists but does not link
// back with the expected type — a link is written on one file only (see
// task.Link), so nothing keeps the two sides in agreement automatically.
// This is what notices a link added on one side of a decision and never
// carried to the other, or a stale one left behind after the other file's
// link was removed or retyped. It is a warning, and never repairable: fixing
// it means writing to the *other* task's file, which is a second author's
// decision to make, not something a single-file operation can decide for
// them. A target that does not exist at all is reported once already, by
// checkLinkTargets, so this skips it rather than reporting it again.
func checkLinkReciprocity(c *collector, entries []store.Entry) {
	byID := map[string]*task.Task{}
	for _, e := range entries {
		if e.Err == nil && e.Task != nil && e.Task.ID != "" {
			byID[e.Task.ID] = e.Task
		}
	}
	for _, e := range entries {
		if e.Err != nil || e.Task == nil {
			continue
		}
		rel := c.rel(e.Path)
		for _, l := range e.Task.Links {
			target, ok := byID[l.ID]
			if !ok {
				continue
			}
			want, ok := reciprocalType(l.Type)
			if !ok || hasLink(target.Links, want, e.Task.ID) {
				continue
			}
			c.add(task.SeverityWarning, rel, false,
				"task %s does not link back with %s; this task records %s:%s",
				l.ID, want, l.Type, l.ID)
		}
	}
}

func hasLink(links []task.Link, typ string, id string) bool {
	for _, l := range links {
		if l.Type == typ && l.ID == id {
			return true
		}
	}
	return false
}

func joinOthers(files []string, self string) string {
	var out []string
	for _, f := range files {
		if f != self {
			out = append(out, f)
		}
	}
	s := ""
	for i, f := range out {
		if i > 0 {
			s += ", "
		}
		s += f
	}
	return s
}

func checkSkills(c *collector, st *store.Store, version string) error {
	if version == "" {
		return nil
	}
	stale, err := skills.Stale(st.Project, version)
	if err != nil {
		return err
	}
	for _, s := range stale {
		c.add(task.SeverityWarning, c.rel(s.Path), false,
			"the %s skill was written by backlog v%s but this is v%s; refresh it with 'backlog init'",
			s.Name, string(s.Action), version)
	}
	return nil
}
