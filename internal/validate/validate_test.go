package validate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// clean is a task file with nothing wrong with it.
const clean = `---
id: t0001
title: A clean task
status: todo
priority: high
tags:
  - bug
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
A description.
`

func newBacklog(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	return st
}

var statusLine = regexp.MustCompile(`(?m)^status: (\S+)\n`)

// writeTask writes a task file the way the CLI lays it out: into the folder
// its content's status line names, with that line removed, since the folder
// is the status. A file whose status is missing or not one of the permitted
// values goes into the todo folder with its content as given, so that the
// only finding it produces is the one the test is about.
func writeTask(t *testing.T, st *store.Store, name, content string) string {
	t.Helper()
	folder := task.StatusTodo
	if m := statusLine.FindStringSubmatch(content); m != nil && task.ValidStatus(m[1]) {
		folder = m[1]
		content = statusLine.ReplaceAllString(content, "")
	}
	return writeTaskIn(t, st.StatusPath(folder), name, content)
}

// writeTaskAsIs writes content unchanged into the given status folder, status
// line and all, the way a file written by the previous format looks.
func writeTaskAsIs(t *testing.T, st *store.Store, folder, name, content string) string {
	t.Helper()
	return writeTaskIn(t, st.StatusPath(folder), name, content)
}

// writeLegacyTask writes a task file directly into .backlog/tasks/, the old
// flat layout.
func writeLegacyTask(t *testing.T, st *store.Store, name, content string) string {
	t.Helper()
	return writeTaskIn(t, st.TasksPath(), name, content)
}

func writeTaskIn(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, st *store.Store, opts Options) *Report {
	t.Helper()
	report, err := Run(st, opts)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return report
}

func find(report *Report, substr string) (Finding, bool) {
	for _, f := range report.Findings {
		if strings.Contains(f.Message, substr) {
			return f, true
		}
	}
	return Finding{}, false
}

func mustFind(t *testing.T, report *Report, substr string) Finding {
	t.Helper()
	f, ok := find(report, substr)
	if !ok {
		t.Fatalf("no finding containing %q; got %v", substr, messages(report))
	}
	return f
}

func messages(report *Report) []string {
	var out []string
	for _, f := range report.Findings {
		out = append(out, f.Severity+" "+f.File+": "+f.Message)
	}
	return out
}

func TestCleanBacklog(t *testing.T) {
	st := newBacklog(t)
	writeTask(t, st, "t0001-a-clean-task.md", clean)

	report := run(t, st, Options{})
	if !report.OK() || report.Errors != 0 || report.Warnings != 0 {
		t.Errorf("a clean backlog produced %v", messages(report))
	}
}

func TestWarningsDoNotFailUnlessStrict(t *testing.T) {
	st := newBacklog(t)
	// An unknown top-level field is author-owned territory: a warning, not an
	// error.
	writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean, "status: todo", "status: todo\nowner: someone", 1))

	report := run(t, st, Options{})
	if !report.OK() {
		t.Errorf("warnings alone must not fail: %v", messages(report))
	}
	if report.Warnings == 0 {
		t.Error("the warning was not reported")
	}
	f := mustFind(t, report, "owner")
	if f.Severity != "warning" {
		t.Errorf("severity = %q, want warning", f.Severity)
	}

	strict := run(t, st, Options{Strict: true})
	if strict.OK() {
		t.Error("strict mode must treat warnings as errors")
	}
	if got := mustFind(t, strict, "owner"); got.Severity != "error" {
		t.Errorf("under strict, severity = %q, want error", got.Severity)
	}
}

func TestErrorAndWarningReportedTogether(t *testing.T) {
	st := newBacklog(t)
	writeTask(t, st, "t0001-not-valid.md", "not a task file at all\n")
	writeTask(t, st, "t0002-drifted-name.md", strings.Replace(
		strings.Replace(clean, "id: t0001", "id: t0002", 1), "title: A clean task", "title: A different title", 1))

	report := run(t, st, Options{})
	if report.Errors != 1 {
		t.Errorf("errors = %d, want 1: %v", report.Errors, messages(report))
	}
	if report.Warnings != 1 {
		t.Errorf("warnings = %d, want 1: %v", report.Warnings, messages(report))
	}
	if report.OK() {
		t.Error("an error must fail the run")
	}
}

func TestStructuralChecks(t *testing.T) {
	t.Run("missing task directory", func(t *testing.T) {
		st := newBacklog(t)
		if err := os.RemoveAll(st.TasksPath()); err != nil {
			t.Fatal(err)
		}
		report := run(t, st, Options{})
		f := mustFind(t, report, "tasks directory is missing")
		if f.Severity != "error" {
			t.Errorf("severity = %q, want error", f.Severity)
		}
	})

	t.Run("stray file among the tasks", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "notes.txt", "scratch\n")
		report := run(t, st, Options{})
		f := mustFind(t, report, "not a task file")
		if !strings.HasSuffix(f.File, "notes.txt") {
			t.Errorf("File = %q, want it to name the stray file", f.File)
		}
	})
}

func TestPerFileChecks(t *testing.T) {
	cases := []struct {
		name     string
		file     string
		content  string
		severity string
		message  string
	}{
		{
			name:     "unparseable frontmatter",
			file:     "t0001-broken.md",
			content:  "---\nid: t0001\ntitle: [unclosed\n---\n",
			severity: "error",
			message:  "not valid YAML",
		},
		{
			name:     "no frontmatter at all",
			file:     "t0001-broken.md",
			content:  "just markdown\n",
			severity: "error",
			message:  "frontmatter",
		},
		{
			name:     "missing title",
			file:     "t0001-x.md",
			content:  "---\nid: t0001\nstatus: todo\ntags: []\n---\n",
			severity: "error",
			message:  "title is missing",
		},
		{
			name:     "tags is not a list",
			file:     "t0001-x.md",
			content:  "---\nid: t0001\ntitle: x\nstatus: todo\ntags: bug\n---\n",
			severity: "error",
			message:  "tags must be a list",
		},
		{
			name:     "empty tag",
			file:     "t0001-x.md",
			content:  "---\nid: t0001\ntitle: x\nstatus: todo\ntags:\n  - \"\"\n---\n",
			severity: "error",
			message:  "tags contains an empty entry",
		},
		{
			name:     "timestamp is not RFC 3339",
			file:     "t0001-x.md",
			content:  "---\nid: t0001\ntitle: x\nstatus: todo\ntags: []\nmetadata:\n  schema: 1\n  created: whenever\n---\n",
			severity: "error",
			message:  "not a valid RFC 3339",
		},
		{
			name:     "misspelled metadata key",
			file:     "t0001-x.md",
			content:  "---\nid: t0001\ntitle: x\nstatus: todo\ntags: []\nmetadata:\n  schema: 1\n  creted: 2026-08-30T20:59:51Z\n---\n",
			severity: "error",
			message:  "did you mean created?",
		},
		{
			name:     "unrecognised top-level field",
			file:     "t0001-x.md",
			content:  strings.Replace(clean, "status: todo", "status: todo\nowner: someone", 1),
			severity: "warning",
			message:  "owner is not a field the CLI understands",
		},
		{
			name:     "identifier disagrees with the file name",
			file:     "t0007-x.md",
			content:  "---\nid: t0003\ntitle: x\nstatus: todo\ntags: []\nmetadata:\n  schema: 1\n  created: 2026-08-30T20:59:51Z\n  refs: []\n---\n",
			severity: "error",
			message:  "the file name says id t0007 but the frontmatter says t0003",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newBacklog(t)
			writeTask(t, st, c.file, c.content)
			report := run(t, st, Options{})
			f := mustFind(t, report, c.message)
			if f.Severity != c.severity {
				t.Errorf("severity = %q, want %q (%v)", f.Severity, c.severity, messages(report))
			}
			if !strings.HasSuffix(f.File, c.file) {
				t.Errorf("File = %q, want it to name %q", f.File, c.file)
			}
		})
	}
}

func TestCrossFileChecks(t *testing.T) {
	t.Run("duplicate identifier", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", clean)
		writeTask(t, st, "t0001-a-copy.md", strings.Replace(clean, "title: A clean task", "title: A copy", 1))

		report := run(t, st, Options{})
		var named int
		for _, f := range report.Findings {
			if strings.Contains(f.Message, "identifier t0001 is used by more than one task") {
				named++
				if f.Repairable {
					t.Error("renumbering is a judgement call and must not be repairable")
				}
			}
		}
		// Both files are named, so either one can be opened from the report.
		if named != 2 {
			t.Errorf("the duplicate was reported on %d files, want 2: %v", named, messages(report))
		}
	})

	t.Run("slug drifted from the title", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-the-old-title.md", clean)
		report := run(t, st, Options{})
		f := mustFind(t, report, "no longer matches the title")
		if f.Severity != "warning" || !f.Repairable {
			t.Errorf("finding = %+v, want a repairable warning", f)
		}
	})

	t.Run("a task in the folder for its status is not flagged", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean, "status: todo", "status: done", 1))
		writeTask(t, st, "t0002-a-clean-task.md", strings.Replace(
			strings.Replace(clean, "id: t0001", "id: t0002", 1),
			"status: todo", "status: declined\nreason: not worth the churn", 1))
		report := run(t, st, Options{})
		if !report.OK() || report.Errors != 0 || report.Warnings != 0 {
			t.Errorf("a done or declined task in its status folder must not be flagged: %v", messages(report))
		}
	})

	t.Run("a leftover status field that disagrees with the folder", func(t *testing.T) {
		st := newBacklog(t)
		writeTaskAsIs(t, st, task.StatusTodo, "t0001-a-clean-task.md",
			strings.Replace(clean, "status: todo", "status: done", 1))
		report := run(t, st, Options{})
		f := mustFind(t, report, `the status field says "done" but the file is in tasks/todo/, so the task's status is todo`)
		if f.Severity != "warning" || !f.Repairable {
			t.Errorf("finding = %+v, want a repairable warning", f)
		}
		if report.Errors != 0 || report.Warnings != 1 {
			t.Errorf("want exactly the one warning, got %v", messages(report))
		}
	})

	t.Run("a leftover status field that agrees with the folder", func(t *testing.T) {
		st := newBacklog(t)
		writeTaskAsIs(t, st, task.StatusTodo, "t0001-a-clean-task.md", clean)
		report := run(t, st, Options{})
		f := mustFind(t, report, "the status field is no longer used: the folder tasks/todo/ is the task's status")
		if f.Severity != "warning" || !f.Repairable || !report.OK() {
			t.Errorf("finding = %+v, OK = %v; want a repairable warning that does not fail the run", f, report.OK())
		}
	})

	t.Run("a file moved between folders by hand is not misplaced", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean, "status: todo", "status: doing", 1))
		report := run(t, st, Options{})
		if len(report.Findings) != 0 {
			t.Errorf("a task in a status folder without a status field produced %v", messages(report))
		}
	})

	t.Run("an old-layout file with no usable status", func(t *testing.T) {
		for name, content := range map[string]string{
			"missing": strings.Replace(clean, "status: todo\n", "", 1),
			"invalid": strings.Replace(clean, "status: todo", "status: blocked", 1),
		} {
			t.Run(name, func(t *testing.T) {
				st := newBacklog(t)
				writeLegacyTask(t, st, "t0001-a-clean-task.md", content)
				report := run(t, st, Options{})
				if report.Errors == 0 {
					t.Errorf("no error for an old-layout file without a usable status: %v", messages(report))
				}
				f := mustFind(t, report, "old file layout")
				if f.Repairable {
					t.Errorf("the old-layout finding is repairable though no folder can be chosen: %+v", f)
				}
			})
		}
	})

	t.Run("a task in the old flat layout", func(t *testing.T) {
		st := newBacklog(t)
		writeLegacyTask(t, st, "t0001-a-clean-task.md", clean)
		report := run(t, st, Options{})
		f := mustFind(t, report, "old file layout")
		if f.Severity != "warning" || !f.Repairable {
			t.Errorf("finding = %+v, want a repairable warning", f)
		}
		if !report.OK() {
			t.Errorf("the old layout must not fail validation: %v", messages(report))
		}
	})

	t.Run("an unknown folder among the status folders", func(t *testing.T) {
		st := newBacklog(t)
		if err := os.MkdirAll(filepath.Join(st.TasksPath(), "archive"), 0o755); err != nil {
			t.Fatal(err)
		}
		report := run(t, st, Options{})
		mustFind(t, report, "not a task file")
	})
}

func TestReferencesAreCheckedButNotResolved(t *testing.T) {
	st := newBacklog(t)
	writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
		"  refs: []", "  refs:\n    - openspec:add-auth\n    - https://example.invalid/issues/9\n    - anything at all", 1))

	report := run(t, st, Options{})
	if !report.OK() || report.Errors != 0 {
		t.Errorf("arbitrary references must be accepted: %v", messages(report))
	}

	st2 := newBacklog(t)
	writeTask(t, st2, "t0001-a-clean-task.md", strings.Replace(clean,
		"  refs: []", "  refs:\n    - \"\"", 1))
	report2 := run(t, st2, Options{})
	f := mustFind(t, report2, "empty reference")
	if f.Severity != "error" {
		t.Errorf("severity = %q, want error", f.Severity)
	}
}

func TestLinkChecks(t *testing.T) {
	t.Run("dangling target is a warning", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
			"metadata:", "links:\n  - type: blocks\n    id: t0099\nmetadata:", 1))
		report := run(t, st, Options{})
		f := mustFind(t, report, "task t0099 (blocks) which does not exist")
		if f.Severity != "warning" || f.Repairable {
			t.Errorf("finding = %+v, want a non-repairable warning", f)
		}
	})

	t.Run("missing reciprocal link is a warning", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
			"metadata:", "links:\n  - type: blocks\n    id: t0002\nmetadata:", 1))
		writeTask(t, st, "t0002-b.md", strings.Replace(strings.Replace(clean, "id: t0001", "id: t0002", 1),
			"title: A clean task", "title: B", 1))

		report := run(t, st, Options{})
		f := mustFind(t, report, "task t0002 does not link back with blocked-by")
		if f.Severity != "warning" || f.Repairable {
			t.Errorf("finding = %+v, want a non-repairable warning: reciprocating means writing the other file, which is that file's author's decision", f)
		}
	})

	t.Run("reciprocal link satisfies the check", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
			"metadata:", "links:\n  - type: blocks\n    id: t0002\nmetadata:", 1))
		writeTask(t, st, "t0002-b.md", strings.Replace(strings.Replace(strings.Replace(clean, "id: t0001", "id: t0002", 1),
			"title: A clean task", "title: B", 1),
			"metadata:", "links:\n  - type: blocked-by\n    id: t0001\nmetadata:", 1))

		report := run(t, st, Options{})
		if _, ok := find(report, "does not link back"); ok {
			t.Errorf("a reciprocated link must not be flagged: %v", messages(report))
		}
	})

	t.Run("related is checked for reciprocity too", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
			"metadata:", "links:\n  - type: related\n    id: t0002\nmetadata:", 1))
		writeTask(t, st, "t0002-b.md", strings.Replace(strings.Replace(clean, "id: t0001", "id: t0002", 1),
			"title: A clean task", "title: B", 1))

		report := run(t, st, Options{})
		mustFind(t, report, "task t0002 does not link back with related")
	})

	t.Run("self-link is an error, not a dangling or missing-reciprocal warning", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean,
			"metadata:", "links:\n  - type: related\n    id: t0001\nmetadata:", 1))
		report := run(t, st, Options{})
		f := mustFind(t, report, "links to itself")
		if f.Severity != "error" {
			t.Errorf("severity = %q, want error", f.Severity)
		}
	})
}

func TestFixIsOptIn(t *testing.T) {
	st := newBacklog(t)
	path := writeTask(t, st, "t0001-the-old-title.md", clean)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	report := run(t, st, Options{})
	if len(report.Repairs) != 0 {
		t.Errorf("validation without --fix reported repairs: %v", report.Repairs)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("the file was moved or renamed without --fix")
	}
	if string(after) != string(before) {
		t.Error("the file was rewritten without --fix")
	}
}

func TestFixRepairsTheUnambiguousFindings(t *testing.T) {
	t.Run("renames a drifted file name", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-the-old-title.md", clean)

		report := run(t, st, Options{Fix: true})
		if _, err := os.Stat(filepath.Join(st.StatusPath(task.StatusTodo), "t0001-a-clean-task.md")); err != nil {
			t.Fatalf("the file was not renamed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(st.StatusPath(task.StatusTodo), "t0001-the-old-title.md")); !os.IsNotExist(err) {
			t.Error("the old name was left behind")
		}
		if len(report.Repairs) == 0 || !strings.Contains(strings.Join(report.Repairs, " "), "renamed") {
			t.Errorf("the rename was not reported: %v", report.Repairs)
		}
		if !report.OK() || report.Warnings != 0 {
			t.Errorf("the finding survived the repair: %v", messages(report))
		}
	})

	t.Run("removes a leftover status field that agrees with the folder", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTaskAsIs(t, st, task.StatusTodo, "t0001-a-clean-task.md", strings.Replace(clean, "schema: 2", "schema: 1", 1))

		report := run(t, st, Options{Fix: true})
		got := readFile(t, path)
		if strings.Contains(got, "status:") || !strings.Contains(got, "  schema: 2\n") {
			t.Errorf("the field was not removed or the format not stamped:\n%s", got)
		}
		if !strings.Contains(strings.Join(report.Repairs, " "), "removed the status field; the folder is the status") {
			t.Errorf("the removal was not reported: %v", report.Repairs)
		}
		if report.Warnings != 0 {
			t.Errorf("the finding survived the repair: %v", messages(report))
		}
	})

	t.Run("the folder wins over a disagreeing status field", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTaskAsIs(t, st, task.StatusTodo, "t0001-a-clean-task.md",
			strings.Replace(clean, "status: todo", "status: done", 1))

		report := run(t, st, Options{Fix: true})
		if _, err := os.Stat(filepath.Join(st.StatusPath(task.StatusDone), "t0001-a-clean-task.md")); !os.IsNotExist(err) {
			t.Error("the file was moved to the folder the field named")
		}
		if got := readFile(t, path); strings.Contains(got, "status:") {
			t.Errorf("the field was not removed:\n%s", got)
		}
		if !strings.Contains(strings.Join(report.Repairs, " "), `removed the status field, which said "done"; the folder's status todo is kept`) {
			t.Errorf("the dropped value was not reported: %v", report.Repairs)
		}
		if report.Warnings != 0 {
			t.Errorf("the finding survived the repair: %v", messages(report))
		}
	})

	t.Run("moves old-layout tasks into status folders", func(t *testing.T) {
		st := newBacklog(t)
		writeLegacyTask(t, st, "t0001-a-clean-task.md", clean)
		writeLegacyTask(t, st, "t0002-a-clean-task.md", strings.Replace(
			strings.Replace(clean, "id: t0001", "id: t0002", 1),
			"status: todo", "status: declined\nreason: not worth the churn", 1))

		report := run(t, st, Options{Fix: true})
		for _, want := range []string{
			filepath.Join(st.StatusPath(task.StatusTodo), "t0001-a-clean-task.md"),
			filepath.Join(st.StatusPath(task.StatusDeclined), "t0002-a-clean-task.md"),
		} {
			if _, err := os.Stat(want); err != nil {
				t.Errorf("not moved: %v", err)
			}
		}
		if legacy, _ := st.LegacyFiles(); len(legacy) != 0 {
			t.Errorf("old-layout files remain: %v", legacy)
		}
		if report.Warnings != 0 {
			t.Errorf("findings survived the repair: %v", messages(report))
		}
	})

	t.Run("adds a missing format version", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean, "  schema: 1\n", "", 1))

		run(t, st, Options{Fix: true})
		if got := readFile(t, path); !strings.Contains(got, "schema: 2") {
			t.Errorf("the format version was not added:\n%s", got)
		}
	})

	t.Run("normalises timestamp formatting", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTask(t, st, "t0001-a-clean-task.md",
			strings.Replace(clean, "created: 2026-08-30T20:59:51Z", "created: 2026-08-30 20:59:51", 1))

		run(t, st, Options{Fix: true})
		if got := readFile(t, path); !strings.Contains(got, "created: 2026-08-30T20:59:51Z") {
			t.Errorf("the timestamp was not normalised:\n%s", got)
		}
	})

	t.Run("de-duplicates tags", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTask(t, st, "t0001-a-clean-task.md",
			strings.Replace(clean, "  - bug\n", "  - bug\n  - bug\n", 1))

		run(t, st, Options{Fix: true})
		got := readFile(t, path)
		if strings.Count(got, "- bug") != 1 {
			t.Errorf("the duplicate tag survived:\n%s", got)
		}
	})
}

func TestFixLeavesAmbiguousFindingsAlone(t *testing.T) {
	t.Run("duplicate identifiers", func(t *testing.T) {
		st := newBacklog(t)
		// Both also have drifted names, so a repair would be visible if one
		// were attempted.
		a := writeTask(t, st, "t0001-old-name-one.md", clean)
		b := writeTask(t, st, "t0001-old-name-two.md", strings.Replace(clean, "title: A clean task", "title: A copy", 1))
		beforeA, beforeB := readFile(t, a), readFile(t, b)

		report := run(t, st, Options{Fix: true})
		if readFile(t, a) != beforeA || readFile(t, b) != beforeB {
			t.Error("a task with a duplicate identifier was modified")
		}
		if _, ok := find(report, "identifier t0001 is used by more than one task"); !ok {
			t.Errorf("the duplicate is no longer reported: %v", messages(report))
		}
	})

	t.Run("unparseable frontmatter", func(t *testing.T) {
		st := newBacklog(t)
		path := writeTask(t, st, "t0001-broken.md", "---\nid: t0001\ntitle: [unclosed\n---\n")
		before := readFile(t, path)

		report := run(t, st, Options{Fix: true})
		if readFile(t, path) != before {
			t.Error("an unparseable file was rewritten")
		}
		if report.OK() {
			t.Error("the error is no longer reported")
		}
	})

	t.Run("an old-layout file with an invalid status is left alone", func(t *testing.T) {
		st := newBacklog(t)
		path := writeLegacyTask(t, st, "t0001-old-name.md", strings.Replace(clean, "status: todo", "status: blocked", 1))
		before := readFile(t, path)

		run(t, st, Options{Fix: true})
		if readFile(t, path) != before {
			t.Error("an old-layout file with an unrecognised status was rewritten or moved")
		}
	})
}

func TestFindingsAreGroupedByFile(t *testing.T) {
	st := newBacklog(t)
	writeTask(t, st, "t0002-b.md", "---\nid: t0002\ntitle: b\nstatus: nope\ntags: []\n---\n")
	writeTask(t, st, "t0001-a.md", "---\nid: t0001\ntitle: a\nstatus: nope\ntags: []\n---\n")

	report := run(t, st, Options{})
	seen := map[string]bool{}
	last := ""
	for _, f := range report.Findings {
		if f.File != last {
			if seen[f.File] {
				t.Fatalf("findings for %q are not contiguous: %v", f.File, messages(report))
			}
			seen[f.File] = true
			last = f.File
		}
	}
	if len(seen) != 2 {
		t.Errorf("got findings for %d files, want 2", len(seen))
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPriorityChecks(t *testing.T) {
	cases := []struct {
		name       string
		content    string
		severity   string
		message    string
		repairable bool
	}{
		{
			name:       "outside the permitted set",
			content:    strings.Replace(clean, "priority: high", "priority: urgent", 1),
			severity:   "error",
			message:    "expected one of high, medium, low",
			repairable: false,
		},
		{
			name:       "missing",
			content:    strings.Replace(clean, "priority: high\n", "", 1),
			severity:   "warning",
			message:    "priority is missing",
			repairable: true,
		},
		{
			name:       "empty",
			content:    strings.Replace(clean, "priority: high", "priority:", 1),
			severity:   "warning",
			message:    "priority is empty",
			repairable: true,
		},
		{
			name:       "not a string",
			content:    strings.Replace(clean, "priority: high", "priority:\n  - high", 1),
			severity:   "error",
			message:    "priority must be a string",
			repairable: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newBacklog(t)
			writeTask(t, st, "t0001-a-clean-task.md", c.content)

			report := run(t, st, Options{})
			f := mustFind(t, report, c.message)
			if f.Severity != c.severity {
				t.Errorf("severity = %q, want %q (%v)", f.Severity, c.severity, messages(report))
			}
			if f.Repairable != c.repairable {
				t.Errorf("Repairable = %v, want %v", f.Repairable, c.repairable)
			}
			// A missing priority is a convention violation, not a reason to
			// fail a commit hook.
			if c.severity == "warning" && !report.OK() {
				t.Errorf("a warning made validation fail: %v", messages(report))
			}
			if c.severity == "error" && report.OK() {
				t.Errorf("an error did not fail validation: %v", messages(report))
			}
		})
	}
}

func TestFixAddsAMissingPriority(t *testing.T) {
	st := newBacklog(t)
	path := writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(clean, "priority: high\n", "", 1))

	report := run(t, st, Options{Fix: true})
	got := readFile(t, path)
	if !strings.Contains(got, "priority: medium") {
		t.Errorf("the default priority was not written:\n%s", got)
	}
	if !strings.Contains(got, "title: A clean task\npriority: medium") {
		t.Errorf("the priority was not written in its canonical place:\n%s", got)
	}
	if len(report.Repairs) == 0 {
		t.Error("the repair was not reported")
	}
	// Nothing should be left to report once the file has been brought up to
	// the convention.
	if !report.OK() || report.Warnings != 0 {
		t.Errorf("the finding survived the repair: %v", messages(report))
	}
}

func TestFixLeavesAnUnrecognisedPriorityAlone(t *testing.T) {
	st := newBacklog(t)
	content := strings.Replace(clean, "priority: high", "priority: urgent", 1)
	path := writeTask(t, st, "t0001-a-clean-task.md", content)
	before := readFile(t, path)

	report := run(t, st, Options{Fix: true})
	got := readFile(t, path)
	if got != before {
		t.Errorf("a value someone typed was rewritten:\n--- got ---\n%s\n--- want ---\n%s", got, before)
	}
	if strings.Contains(got, "priority: medium") {
		t.Error("the default was substituted for a deliberate value")
	}
	// Still reported, so the author is the one who decides what it should be.
	f := mustFind(t, report, "expected one of high, medium, low")
	if f.Severity != "error" {
		t.Errorf("severity = %q, want error", f.Severity)
	}
}

func TestReasonChecks(t *testing.T) {
	declined := strings.Replace(clean, "status: todo", "status: declined", 1)
	cases := []struct {
		name    string
		content string
		message string
	}{
		{
			name:    "declined with no reason",
			content: declined,
			message: "no reason is recorded",
		},
		{
			name:    "declined with an empty reason",
			content: strings.Replace(declined, "priority: high", "priority: high\nreason:", 1),
			message: "no reason is recorded",
		},
		{
			name:    "reason on a task that is not declined",
			content: strings.Replace(clean, "priority: high", "priority: high\nreason: not worth it", 1),
			message: "a reason applies only to a declined task",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newBacklog(t)
			writeTask(t, st, "t0001-a-clean-task.md", c.content)

			report := run(t, st, Options{})
			f := mustFind(t, report, c.message)
			if f.Severity != "error" {
				t.Errorf("severity = %q, want error (%v)", f.Severity, messages(report))
			}
			// One needs prose written and the other needs prose deleted; neither
			// is a correction a tool can make.
			if f.Repairable {
				t.Error("the pairing finding was marked repairable")
			}
			if report.OK() {
				t.Errorf("an error did not fail validation: %v", messages(report))
			}
		})
	}

	t.Run("a declined task with a reason is clean", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "t0001-a-clean-task.md",
			strings.Replace(declined, "priority: high", "priority: high\nreason: the cost outweighs the benefit", 1))

		report := run(t, st, Options{})
		if !report.OK() || report.Errors != 0 {
			t.Errorf("a well-formed decline was reported: %v", messages(report))
		}
	})
}

func TestDeclinedTaskInItsFolderIsNotFlagged(t *testing.T) {
	st := newBacklog(t)
	writeTask(t, st, "t0001-a-clean-task.md", strings.Replace(
		strings.Replace(clean, "status: todo", "status: declined", 1),
		"priority: high", "priority: high\nreason: not worth the churn", 1))

	report := run(t, st, Options{})
	if !report.OK() || report.Errors != 0 || report.Warnings != 0 {
		t.Errorf("a declined task in tasks/declined/ must not be flagged: %v", messages(report))
	}
}

func TestFixLeavesTheReasonPairingAlone(t *testing.T) {
	t.Run("does not invent a reason", func(t *testing.T) {
		st := newBacklog(t)
		content := strings.Replace(clean, "status: todo", "status: declined", 1)
		path := writeTask(t, st, "t0001-a-clean-task.md", content)
		before := readFile(t, path)

		report := run(t, st, Options{Fix: true})
		if got := readFile(t, path); got != before {
			t.Errorf("the file was rewritten:\n--- got ---\n%s\n--- want ---\n%s", got, before)
		}
		if f := mustFind(t, report, "no reason is recorded"); f.Severity != "error" {
			t.Errorf("severity = %q, want error", f.Severity)
		}
	})

	t.Run("does not delete a misplaced reason", func(t *testing.T) {
		st := newBacklog(t)
		content := strings.Replace(clean, "priority: high", "priority: high\nreason: not worth it", 1)
		path := writeTask(t, st, "t0001-a-clean-task.md", content)
		before := readFile(t, path)

		report := run(t, st, Options{Fix: true})
		got := readFile(t, path)
		if got != before {
			t.Errorf("the file was rewritten:\n--- got ---\n%s\n--- want ---\n%s", got, before)
		}
		if !strings.Contains(got, "reason: not worth it") {
			t.Error("prose someone wrote was deleted by --fix")
		}
		if f := mustFind(t, report, "a reason applies only to a declined task"); f.Severity != "error" {
			t.Errorf("severity = %q, want error", f.Severity)
		}
	})
}

func TestFormatFindings(t *testing.T) {
	t.Run("an old backlog is told to migrate", func(t *testing.T) {
		st := newBacklog(t)
		if err := os.Remove(st.ConfigPath()); err != nil {
			t.Fatal(err)
		}
		writeTask(t, st, "001-a-clean-task.md", strings.Replace(clean, "id: t0001", "id: 1", 1))
		report := run(t, st, Options{})
		f := mustFind(t, report, "run 'backlog migrate'")
		if f.Severity != "warning" || f.Repairable || f.File != ".backlog/config.yaml" {
			t.Errorf("finding = %+v", f)
		}
		if !report.OK() {
			t.Error("an unmigrated backlog fails validation; it must only warn")
		}
	})
	t.Run("a sequential number in a migrated backlog", func(t *testing.T) {
		st := newBacklog(t)
		writeTask(t, st, "001-a-clean-task.md", strings.Replace(clean, "id: t0001", "id: 1", 1))
		mustFind(t, run(t, st, Options{}), "1 task(s) carry a sequential number")
	})
	t.Run("a newer format is an error", func(t *testing.T) {
		st := newBacklog(t)
		if err := st.WriteConfig(store.RepoVersion + 1); err != nil {
			t.Fatal(err)
		}
		if f := mustFind(t, run(t, st, Options{}), "newer than this build"); f.Severity != "error" {
			t.Errorf("finding = %+v", f)
		}
	})
	t.Run("an old number recorded twice", func(t *testing.T) {
		st := newBacklog(t)
		withLegacy := strings.Replace(clean, "  refs: []\n", "  refs: []\n  legacy-id: 4\n", 1)
		writeTask(t, st, "t0001-a-clean-task.md", withLegacy)
		writeTask(t, st, "t0002-a-clean-task.md", strings.Replace(withLegacy, "id: t0001", "id: t0002", 1))
		mustFind(t, run(t, st, Options{}), "metadata.legacy-id 4 is recorded on more than one task")
	})
}
