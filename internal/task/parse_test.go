package task

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const canonical = `---
id: 1
title: Race in session cache
priority: high
tags:
  - bug
  - concurrency
links: []
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  source:
    files:
      - internal/session/cache.go
    branch: main
    commit: 0badc0ffee
  refs:
    - openspec:add-auth
---
Two goroutines write the map.

A second paragraph, kept verbatim.
`

// parseOK parses content as a file still in the old flat layout, where the
// frontmatter status field is what the status is read from.
func parseOK(t *testing.T, name, content string) *Task {
	t.Helper()
	return parseIn(t, name, "", content)
}

// parseIn parses content as a file lying in the given status folder.
func parseIn(t *testing.T, name, folder, content string) *Task {
	t.Helper()
	task, err := Parse(name, folder, []byte(content))
	if err != nil {
		t.Fatalf("Parse(%q) failed: %v", name, err)
	}
	return task
}

func TestParseReadsEveryField(t *testing.T) {
	got := parseIn(t, "001-race-in-session-cache.md", StatusTodo, canonical)

	if got.ID != "1" {
		t.Errorf("ID = %v, want 1", got.ID)
	}
	if got.Title != "Race in session cache" {
		t.Errorf("Title = %q", got.Title)
	}
	if got.Status != StatusTodo {
		t.Errorf("Status = %q", got.Status)
	}
	if got.Priority != PriorityHigh {
		t.Errorf("Priority = %q", got.Priority)
	}
	if strings.Join(got.Tags, ",") != "bug,concurrency" {
		t.Errorf("Tags = %v", got.Tags)
	}
	if got.Meta.Schema != 2 || got.Meta.Created != "2026-08-30T20:59:51Z" || got.Meta.Author != AuthorAgent {
		t.Errorf("Meta = %+v", got.Meta)
	}
	if strings.Join(got.Meta.Source.Files, ",") != "internal/session/cache.go" {
		t.Errorf("Source.Files = %v", got.Meta.Source.Files)
	}
	if got.Meta.Source.Branch != "main" || got.Meta.Source.Commit != "0badc0ffee" {
		t.Errorf("Source = %+v", got.Meta.Source)
	}
	if strings.Join(got.Meta.Refs, ",") != "openspec:add-auth" {
		t.Errorf("Refs = %v", got.Meta.Refs)
	}
	if !strings.Contains(got.Body, "A second paragraph, kept verbatim.") {
		t.Errorf("body lost a paragraph: %q", got.Body)
	}
	if len(got.Issues) != 0 {
		t.Errorf("clean file produced issues: %v", got.Issues)
	}
}

// A file the CLI wrote has to survive a read and a write unchanged, or every
// unrelated status change would show up as a reformatting diff.
func TestRoundTripIsByteIdentical(t *testing.T) {
	files := map[string]string{
		"canonical": canonical,
		"minimal": `---
id: 3
title: A bare task
priority: medium
tags: []
links: []
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: human
  refs: []
---
`,
		"empty body": `---
id: 4
title: No description at all
priority: low
tags: []
links: []
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`,
		"quoted title": `---
id: 5
title: 'Кириллический заголовок: проверка'
priority: medium
tags: []
links: []
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`,
		"with links": `---
id: 6
title: Depends on the migration
priority: medium
tags: []
links:
  - type: blocked-by
    id: 2
  - type: related
    id: 9
metadata:
  schema: 2
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`,
	}
	for name, content := range files {
		t.Run(name, func(t *testing.T) {
			got := parseIn(t, "001-x.md", StatusTodo, content)
			if out := string(got.Bytes()); out != content {
				t.Errorf("round trip changed the file.\n--- got ---\n%s\n--- want ---\n%s", out, content)
			}
		})
	}
}

func TestParseRecoversMissingIDFromFileName(t *testing.T) {
	content := `---
title: The identifier went missing
status: todo
tags: []
metadata:
  schema: 1
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`
	got := parseOK(t, "017-the-identifier-went-missing.md", content)
	if got.ID != "17" {
		t.Errorf("ID = %v, want 17 recovered from the file name", got.ID)
	}
	if !hasIssue(got, SeverityError, "recovered 17") {
		t.Errorf("expected an issue reporting the recovery, got %v", got.Issues)
	}
	if !strings.Contains(string(got.Bytes()), "id: 17") {
		t.Error("the recovered identifier was not written back")
	}
}

func TestParseReportsInvalidStatusWithoutFailing(t *testing.T) {
	content := `---
id: 1
title: Task with a bad status
status: in-progress
tags: []
metadata:
  schema: 1
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`
	got := parseOK(t, "001-x.md", content)
	if got.Status != "in-progress" {
		t.Errorf("the raw status was not kept: %q", got.Status)
	}
	if !hasIssue(got, SeverityError, "expected one of") {
		t.Errorf("expected an error issue naming the permitted values, got %v", got.Issues)
	}
}

func TestParseFailsOnlyWhenThereIsNothingToRead(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"no frontmatter", "Just a markdown file.\n"},
		{"unterminated frontmatter", "---\nid: 1\ntitle: x\n"},
		{"not valid YAML", "---\nid: 1\n title: [unclosed\n---\n"},
		{"frontmatter is not a mapping", "---\n- a\n- b\n---\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Parse("001-x.md", "", []byte(c.content)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestParseToleranceCases(t *testing.T) {
	cases := []struct {
		name     string
		content  string
		severity Severity
		contains string
	}{
		{
			name:     "misspelled metadata key",
			content:  meta("  creted: 2026-08-30T20:59:51Z\n"),
			severity: SeverityError,
			contains: "did you mean created?",
		},
		{
			name:     "unknown metadata key with no near miss",
			content:  meta("  banana: 3\n"),
			severity: SeverityError,
			contains: "metadata.banana is not a permitted key",
		},
		{
			name:     "empty reference",
			content:  meta("  refs:\n    - \"\"\n"),
			severity: SeverityError,
			contains: "empty reference",
		},
		{
			name:     "arbitrary reference is accepted",
			content:  meta("  refs:\n    - anything at all #42\n"),
			severity: "",
		},
		{
			name:     "loose timestamp is repairable",
			content:  meta("  created: 2026-08-30 20:59:51\n"),
			severity: SeverityWarning,
			contains: "not RFC 3339",
		},
		{
			name:     "unusable timestamp is an error",
			content:  meta("  created: last tuesday\n"),
			severity: SeverityError,
			contains: "not a valid RFC 3339",
		},
		{
			name:     "duplicate tag",
			content:  "---\nid: 1\ntitle: x\nstatus: todo\ntags:\n  - bug\n  - bug\n---\n",
			severity: SeverityWarning,
			contains: "more than once",
		},
		{
			name:     "unknown author",
			content:  meta("  author: robot\n"),
			severity: SeverityError,
			contains: "metadata.author",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOK(t, "001-x.md", c.content)
			if c.severity == "" {
				if countSeverity(got, SeverityError) != 0 {
					t.Errorf("expected no errors, got %v", got.Issues)
				}
				return
			}
			if !hasIssue(got, c.severity, c.contains) {
				t.Errorf("expected a %s containing %q, got %v", c.severity, c.contains, got.Issues)
			}
		})
	}
}

func TestParseDeduplicatesTagsOnRead(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\ntags:\n  - bug\n  - bug\n  - flake\n---\n")
	if strings.Join(got.Tags, ",") != "bug,flake" {
		t.Errorf("Tags = %v, want the duplicate dropped", got.Tags)
	}
}

func TestParseReadsLinks(t *testing.T) {
	got := parseOK(t, "001-x.md",
		"---\nid: 1\ntitle: x\nstatus: todo\nlinks:\n  - type: blocks\n    id: 2\n  - type: related\n    id: 3\n---\n")
	want := []Link{{Type: LinkBlocks, ID: "2"}, {Type: LinkRelated, ID: "3"}}
	if len(got.Links) != len(want) || got.Links[0] != want[0] || got.Links[1] != want[1] {
		t.Errorf("Links = %+v, want %+v", got.Links, want)
	}
	if countSeverity(got, SeverityError) != 0 {
		t.Errorf("valid links produced errors: %v", got.Issues)
	}
}

func TestParseLinkToleranceCases(t *testing.T) {
	cases := []struct {
		name     string
		links    string
		severity Severity
		contains string
	}{
		{
			name:     "unknown link type",
			links:    "links:\n  - type: blockd-by\n    id: 2\n",
			severity: SeverityError,
			contains: "did you mean blocked-by?",
		},
		{
			name:     "unknown link type with no near miss",
			links:    "links:\n  - type: banana\n    id: 2\n",
			severity: SeverityError,
			contains: "expected one of",
		},
		{
			name:     "missing id",
			links:    "links:\n  - type: related\n",
			severity: SeverityError,
			contains: "has an id that is not a task identifier",
		},
		{
			name:     "non-positive id",
			links:    "links:\n  - type: related\n    id: 0\n",
			severity: SeverityError,
			contains: "not a task identifier, found \"0\"",
		},
		{
			name:     "links to itself",
			links:    "links:\n  - type: related\n    id: 1\n",
			severity: SeverityError,
			contains: "links to itself",
		},
		{
			name:     "duplicate link",
			links:    "links:\n  - type: related\n    id: 2\n  - type: related\n    id: 2\n",
			severity: SeverityWarning,
			contains: "more than once",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\n"+c.links+"---\n")
			if !hasIssue(got, c.severity, c.contains) {
				t.Errorf("expected a %s containing %q, got %v", c.severity, c.contains, got.Issues)
			}
		})
	}
}

// meta wraps a metadata fragment in an otherwise clean task file.
func meta(fragment string) string {
	return "---\nid: 1\ntitle: x\nstatus: todo\ntags: []\nmetadata:\n  schema: 1\n" + fragment + "---\n"
}

func hasIssue(t *Task, sev Severity, substr string) bool {
	for _, is := range t.Issues {
		if is.Severity == sev && strings.Contains(is.Message, substr) {
			return true
		}
	}
	return false
}

func countSeverity(t *Task, sev Severity) int {
	n := 0
	for _, is := range t.Issues {
		if is.Severity == sev {
			n++
		}
	}
	return n
}

func TestParsePreservesUnknownTopLevelField(t *testing.T) {
	content := `---
id: 1
title: Task with an experiment
status: todo
priority: high
severity: blocker
tags: []
metadata:
  schema: 1
  created: 2026-08-30T20:59:51Z
  author: agent
  refs: []
---
`
	got := parseOK(t, "001-x.md", content)
	if got.Title != "Task with an experiment" {
		t.Fatalf("the task did not survive the unknown field: %+v", got)
	}
	out := string(got.Bytes())
	if !strings.Contains(out, "severity: blocker") {
		t.Errorf("the unknown field was dropped on write:\n%s", out)
	}
	// The top level is author-owned, so an unknown key is room to experiment.
	if !hasIssue(got, SeverityWarning, "severity") {
		t.Errorf("expected a warning about the unknown field, got %v", got.Issues)
	}
	if countSeverity(got, SeverityError) != 0 {
		t.Errorf("an unknown top-level field must not be an error: %v", got.Issues)
	}
}

// priority is a field the CLI understands, so it must never be reported the way
// an unrecognised key is.
func TestParseTreatsPriorityAsAKnownField(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\ntags: []\n---\n")
	if got.Priority != PriorityHigh {
		t.Errorf("Priority = %q, want %q", got.Priority, PriorityHigh)
	}
	if hasIssue(got, SeverityWarning, "not a field the CLI understands") {
		t.Errorf("priority was reported as an unrecognised field: %v", got.Issues)
	}
	if countSeverity(got, SeverityError) != 0 {
		t.Errorf("a valid priority produced errors: %v", got.Issues)
	}
}

func TestParsePriorityCases(t *testing.T) {
	const shell = "---\nid: 1\ntitle: x\nstatus: todo\n%stags: []\n---\n"
	cases := []struct {
		name     string
		fragment string
		want     string
		severity Severity
		contains string
	}{
		{
			name:     "permitted value",
			fragment: "priority: low\n",
			want:     PriorityLow,
			severity: "",
		},
		{
			name:     "absent is the default, and repairable",
			fragment: "",
			want:     DefaultPriority,
			severity: SeverityWarning,
			contains: "priority is missing",
		},
		{
			name:     "empty is the default, and repairable",
			fragment: "priority:\n",
			want:     DefaultPriority,
			severity: SeverityWarning,
			contains: "priority is empty",
		},
		{
			name:     "outside the permitted set is kept verbatim",
			fragment: "priority: urgent\n",
			want:     "urgent",
			severity: SeverityError,
			contains: "expected one of",
		},
		{
			name:     "not a string",
			fragment: "priority:\n  - high\n",
			want:     "",
			severity: SeverityError,
			contains: "priority must be a string",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOK(t, "001-x.md", fmt.Sprintf(shell, c.fragment))
			if got.Priority != c.want {
				t.Errorf("Priority = %q, want %q", got.Priority, c.want)
			}
			if c.severity == "" {
				// The shell carries no metadata block, which warns on its own;
				// what matters here is that priority contributed nothing.
				if hasIssue(got, SeverityWarning, "priority") || hasIssue(got, SeverityError, "priority") {
					t.Errorf("a valid priority produced issues: %v", got.Issues)
				}
				return
			}
			if !hasIssue(got, c.severity, c.contains) {
				t.Errorf("expected a %s containing %q, got %v", c.severity, c.contains, got.Issues)
			}
			// Only the missing and empty cases may be repaired; a value someone
			// typed is a judgement and must block repair instead.
			wantRepairable := c.severity == SeverityWarning
			if got.HasRepairableIssue() != wantRepairable {
				t.Errorf("HasRepairableIssue = %v, want %v", got.HasRepairableIssue(), wantRepairable)
			}
			if got.HasBlockingIssue() != (c.severity == SeverityError) {
				t.Errorf("HasBlockingIssue = %v, want %v", got.HasBlockingIssue(), c.severity == SeverityError)
			}
		})
	}
}

func TestWriteAddsTheDefaultPriorityToAFileWithout(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\ntags: []\n---\n")
	out := string(got.Bytes())
	if !strings.Contains(out, "priority: medium\n") {
		t.Errorf("the default was not written down:\n%s", out)
	}
	// It belongs with the other author-owned judgements, right after title.
	if !strings.Contains(out, "title: x\npriority: medium\n") {
		t.Errorf("priority was not written after title:\n%s", out)
	}
}

func TestUnrelatedWritePreservesPriority(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\ntags: []\n---\n")
	got.Status = StatusDoing
	out := string(got.Bytes())
	if !strings.Contains(out, "priority: high\n") {
		t.Errorf("a status change lost the priority:\n%s", out)
	}
	// The status is the folder Save picks, never a line in the file.
	if strings.Contains(out, "status:") {
		t.Errorf("the status was written into the file:\n%s", out)
	}
}

// reason is a field the CLI understands, so it must never be reported the way
// an unrecognised key is.
func TestParseTreatsReasonAsAKnownField(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: declined\npriority: high\nreason: superseded by the rewrite\ntags: []\n---\n")
	if got.Reason != "superseded by the rewrite" {
		t.Errorf("Reason = %q", got.Reason)
	}
	if hasIssue(got, SeverityWarning, "not a field the CLI understands") {
		t.Errorf("reason was reported as an unrecognised field: %v", got.Issues)
	}
	if countSeverity(got, SeverityError) != 0 {
		t.Errorf("a declined task with a reason produced errors: %v", got.Issues)
	}
}

func TestParseReasonValueCases(t *testing.T) {
	const shell = "---\nid: 1\ntitle: x\nstatus: declined\n%stags: []\n---\n"
	cases := []struct {
		name     string
		fragment string
		want     string
		contains string
	}{
		{
			name:     "a string is stored verbatim",
			fragment: "reason: the fix costs more than the bug\n",
			want:     "the fix costs more than the bug",
		},
		{
			name:     "a list is not a reason",
			fragment: "reason:\n  - too costly\n",
			contains: "reason must be a string",
		},
		{
			name:     "a mapping is not a reason",
			fragment: "reason:\n  why: too costly\n",
			contains: "reason must be a string",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOK(t, "001-x.md", fmt.Sprintf(shell, c.fragment))
			if got.Reason != c.want {
				t.Errorf("Reason = %q, want %q", got.Reason, c.want)
			}
			if c.contains == "" {
				if countSeverity(got, SeverityError) != 0 {
					t.Errorf("a valid reason produced errors: %v", got.Issues)
				}
				return
			}
			if !hasIssue(got, SeverityError, c.contains) {
				t.Errorf("expected an error containing %q, got %v", c.contains, got.Issues)
			}
			// Neither a reason to write nor one to delete is something --fix can
			// decide, so every reason error has to block repair.
			if !got.HasBlockingIssue() {
				t.Errorf("a malformed reason did not block repair: %v", got.Issues)
			}
		})
	}
}

func TestParseReasonAndStatusMustAgree(t *testing.T) {
	const shell = "---\nid: 1\ntitle: x\nstatus: %s\n%stags: []\n---\n"
	cases := []struct {
		name     string
		status   string
		fragment string
		contains string
	}{
		{
			name:     "declined with a reason is the pairing that is asked for",
			status:   StatusDeclined,
			fragment: "reason: not worth the churn\n",
		},
		{
			name:     "declined without a reason",
			status:   StatusDeclined,
			contains: "no reason is recorded",
		},
		{
			name:     "declined with an empty reason",
			status:   StatusDeclined,
			fragment: "reason:\n",
			contains: "no reason is recorded",
		},
		{
			name:     "declined with a whitespace-only reason",
			status:   StatusDeclined,
			fragment: "reason: '   '\n",
			contains: "no reason is recorded",
		},
		{
			name:   "done without a reason",
			status: StatusDone,
		},
		{
			name:     "done with a reason",
			status:   StatusDone,
			fragment: "reason: not worth the churn\n",
			contains: "a reason applies only to a declined task",
		},
		{
			name:   "todo without a reason",
			status: StatusTodo,
		},
		{
			name:     "todo with a reason",
			status:   StatusTodo,
			fragment: "reason: not worth the churn\n",
			contains: "a reason applies only to a declined task",
		},
	}
	// The pairing is checked against the status however it was learned: from
	// the folder the file lies in, or from the field of a file still in the
	// old flat layout.
	inFolder := func(t *testing.T, status, fragment string) *Task {
		return parseIn(t, "001-x.md", status, fmt.Sprintf("---\nid: 1\ntitle: x\n%stags: []\n---\n", fragment))
	}
	flat := func(t *testing.T, status, fragment string) *Task {
		return parseOK(t, "001-x.md", fmt.Sprintf(shell, status, fragment))
	}
	modes := []struct {
		name  string
		parse func(t *testing.T, status, fragment string) *Task
	}{{"status folder", inFolder}, {"old flat layout", flat}}
	for _, m := range modes {
		for _, c := range cases {
			t.Run(m.name+"/"+c.name, func(t *testing.T) {
				got := m.parse(t, c.status, c.fragment)
				if c.contains == "" {
					if countSeverity(got, SeverityError) != 0 {
						t.Errorf("a well-paired file produced errors: %v", got.Issues)
					}
					return
				}
				if !hasIssue(got, SeverityError, c.contains) {
					t.Errorf("expected an error containing %q, got %v", c.contains, got.Issues)
				}
				if !got.HasBlockingIssue() {
					t.Errorf("the pairing error did not block repair: %v", got.Issues)
				}
			})
		}
	}
}

func TestWriteEmitsReasonOnlyWhenThereIsOne(t *testing.T) {
	declined := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: declined\npriority: high\nreason: 'the cost outweighs the benefit: the call site is cold'\ntags: []\n---\n")
	out := string(declined.Bytes())
	// A colon inside the prose has to survive as prose rather than turning the
	// value into a mapping.
	if !strings.Contains(out, "reason: 'the cost outweighs the benefit: the call site is cold'\n") {
		t.Errorf("the reason did not round-trip:\n%s", out)
	}
	// It belongs with the other author-owned judgements, right after priority.
	if !strings.Contains(out, "priority: high\nreason: ") {
		t.Errorf("reason was not written after priority:\n%s", out)
	}
	again := parseOK(t, "001-x.md", out)
	if again.Reason != declined.Reason {
		t.Errorf("reason changed on the second read: %q", again.Reason)
	}

	live := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\ntags: []\n---\n")
	if out := string(live.Bytes()); strings.Contains(out, "reason") {
		t.Errorf("a todo task gained a reason key:\n%s", out)
	}
}

func TestUnrelatedWritePreservesReason(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: declined\npriority: low\nreason: superseded by the rewrite\ntags: []\n---\n")
	got.Priority = PriorityHigh
	out := string(got.Bytes())
	if !strings.Contains(out, "reason: superseded by the rewrite\n") {
		t.Errorf("a priority change lost the reason:\n%s", out)
	}
	if !strings.Contains(out, "priority: high\n") {
		t.Errorf("the priority change was not written:\n%s", out)
	}
}

// assignee is a field the CLI understands, so it must never be reported the
// way an unrecognised key is.
func TestParseTreatsAssigneeAsAKnownField(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\nassignee: alice\ntags: []\n---\n")
	if got.Assignee != "alice" {
		t.Errorf("Assignee = %q", got.Assignee)
	}
	if hasIssue(got, SeverityWarning, "not a field the CLI understands") {
		t.Errorf("assignee was reported as an unrecognised field: %v", got.Issues)
	}
	if countSeverity(got, SeverityError) != 0 {
		t.Errorf("a valid assignee produced errors: %v", got.Issues)
	}
}

// Unlike reason, assignee has no status it must pair with: a task can be
// assigned in any status, including done or declined, as a record of who did
// the work.
func TestParseAssigneeHasNoStatusPairing(t *testing.T) {
	for _, status := range Statuses {
		fragment := "reason: because\n"
		if status != StatusDeclined {
			fragment = ""
		}
		content := fmt.Sprintf("---\nid: 1\ntitle: x\nstatus: %s\npriority: high\nassignee: alice\n%stags: []\n---\n", status, fragment)
		got := parseOK(t, "001-x.md", content)
		if got.Assignee != "alice" {
			t.Errorf("status %s: Assignee = %q", status, got.Assignee)
		}
	}
}

func TestParseAssigneeValueCases(t *testing.T) {
	const shell = "---\nid: 1\ntitle: x\nstatus: todo\n%stags: []\n---\n"
	cases := []struct {
		name     string
		fragment string
		want     string
		contains string
	}{
		{
			name:     "a string is stored verbatim",
			fragment: "assignee: alice\n",
			want:     "alice",
		},
		{
			name:     "a missing assignee is unassigned",
			fragment: "",
			want:     "",
		},
		{
			name:     "a list is not an assignee",
			fragment: "assignee:\n  - alice\n",
			contains: "assignee must be a string",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOK(t, "001-x.md", fmt.Sprintf(shell, c.fragment))
			if got.Assignee != c.want {
				t.Errorf("Assignee = %q, want %q", got.Assignee, c.want)
			}
			if c.contains == "" {
				if countSeverity(got, SeverityError) != 0 {
					t.Errorf("a valid assignee produced errors: %v", got.Issues)
				}
				return
			}
			if !hasIssue(got, SeverityError, c.contains) {
				t.Errorf("expected an error containing %q, got %v", c.contains, got.Issues)
			}
		})
	}
}

func TestAssigneeRoundTripsAndOmitsWhenEmpty(t *testing.T) {
	assigned := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\nassignee: alice\ntags: []\n---\n")
	out := string(assigned.Bytes())
	if !strings.Contains(out, "assignee: alice\n") {
		t.Errorf("assignee was not written back:\n%s", out)
	}

	unassigned := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: high\ntags: []\n---\n")
	out = string(unassigned.Bytes())
	if strings.Contains(out, "assignee") {
		t.Errorf("an unassigned task gained an assignee key:\n%s", out)
	}
}

func TestUnrelatedWritePreservesAssignee(t *testing.T) {
	got := parseOK(t, "001-x.md", "---\nid: 1\ntitle: x\nstatus: todo\npriority: low\nassignee: alice\ntags: []\n---\n")
	got.Priority = PriorityHigh
	out := string(got.Bytes())
	if !strings.Contains(out, "assignee: alice\n") {
		t.Errorf("a priority change lost the assignee:\n%s", out)
	}
	if !strings.Contains(out, "priority: high\n") {
		t.Errorf("the priority change was not written:\n%s", out)
	}
}

// A file in a status folder that still carries a status field from the
// previous format takes its status from the folder, whatever the field says,
// and the field is neither an error nor an unrecognised key.
func TestParseLeftoverStatusFieldDefersToTheFolder(t *testing.T) {
	cases := []struct {
		name      string
		field     string
		wantValue string
	}{
		{"agrees with the folder", "status: todo\n", "todo"},
		{"disagrees with the folder", "status: done\n", "done"},
		{"outside the permitted set", "status: in-progress\n", "in-progress"},
		{"not a string", "status:\n  - todo\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseIn(t, "001-x.md", StatusTodo, "---\nid: 1\ntitle: x\n"+c.field+"priority: low\ntags: []\n---\n")
			if got.Status != StatusTodo {
				t.Errorf("Status = %q, want the folder's todo", got.Status)
			}
			if !got.HasStatusField || got.StatusFieldValue != c.wantValue {
				t.Errorf("leftover field = (%v, %q), want (true, %q)", got.HasStatusField, got.StatusFieldValue, c.wantValue)
			}
			for _, is := range got.Issues {
				if strings.Contains(is.Message, "status") {
					t.Errorf("the leftover field raised a parse issue; validate is what reports it: %v", is)
				}
			}
		})
	}
}

func TestParseInFolderWithoutStatusFieldIsClean(t *testing.T) {
	// A schema-1 file without a status field cannot come from the old binary,
	// but is a perfectly good file and is not reported for its version alone.
	got := parseIn(t, "001-x.md", StatusDoing, "---\nid: 1\ntitle: x\npriority: low\ntags: []\nlinks: []\nmetadata:\n  schema: 1\n  created: 2026-08-30T20:59:51Z\n  author: agent\n  refs: []\n---\n")
	if got.Status != StatusDoing || got.HasStatusField {
		t.Errorf("Status = %q, HasStatusField = %v", got.Status, got.HasStatusField)
	}
	if len(got.Issues) != 0 {
		t.Errorf("issues = %v, want none", got.Issues)
	}
}

func TestWriteDropsTheLeftoverStatusField(t *testing.T) {
	got := parseIn(t, "001-x.md", StatusTodo, "---\nid: 1\ntitle: x\nstatus: done\nowner: someone\npriority: low\ntags: []\nlinks: []\nmetadata:\n  schema: 1\n  created: 2026-08-30T20:59:51Z\n  author: agent\n  refs: []\n---\n")
	out := string(got.Bytes())
	if strings.Contains(out, "status:") {
		t.Errorf("the leftover status field was written back:\n%s", out)
	}
	if !strings.Contains(out, "owner: someone\n") {
		t.Errorf("an unrecognised field was lost along with status:\n%s", out)
	}
	if !strings.Contains(out, "  schema: 2\n") {
		t.Errorf("the rewrite did not declare the current format:\n%s", out)
	}
	got.MarkWritten()
	if got.Meta.Schema != SchemaVersion || got.HasStatusField {
		t.Errorf("after MarkWritten: schema %d, HasStatusField %v", got.Meta.Schema, got.HasStatusField)
	}
}

func TestNewTaskIsStampedWithTheCurrentFormat(t *testing.T) {
	nt := New("A finding", "", nil, nil, nil, AuthorAgent, "", Source{}, time.Date(2026, 8, 30, 20, 59, 51, 0, time.UTC))
	out := string(nt.Bytes())
	if !strings.Contains(out, "  schema: 2\n") || strings.Contains(out, "status:") {
		t.Errorf("a new task is not in format 2:\n%s", out)
	}
}
