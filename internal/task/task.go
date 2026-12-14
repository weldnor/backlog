// Package task defines the on-disk representation of a single backlog task:
// its model, the frontmatter schema, and the rules for reading and writing it.
//
// Both a person and an agent edit these files, and the agent will sometimes
// edit them without going through the CLI. Reading is therefore deliberately
// tolerant: deviations are reported as issues rather than refused, so that
// `backlog validate` — not a crash in an unrelated command — is what tells the
// author something is wrong.
package task

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// SchemaVersion is the format version stamped into metadata.schema. Version 2
// is the format in which a task's status is recorded only by the folder its
// file lies in; version 1 files also carried a `status` field.
const SchemaVersion = 2

// StatusField is the frontmatter key that held the status before the folder
// became its only record. It is still read from files in the old flat
// layout, and reported and dropped everywhere else.
const StatusField = "status"

// The five permitted statuses. StatusDone and StatusDeclined are terminal;
// the other three are not.
const (
	// StatusNew is where every task lands the moment it is captured. It is
	// unreviewed: nobody has yet judged whether the finding is worth doing at
	// all. A task leaves it by being looked at — moved to StatusTodo once a
	// person decides it is worth doing, or straight to StatusDeclined or
	// StatusDone without ever passing through StatusTodo.
	StatusNew   = "new"
	StatusTodo  = "todo"
	StatusDoing = "doing"
	StatusDone  = "done"
	// StatusDeclined records a finding that was recorded correctly and that a
	// reviewer decided not to act on. It is terminal like StatusDone, and it
	// is the disposition that keeps the decision findable instead of deleting
	// it along with its reasoning.
	StatusDeclined = "declined"
)

// Statuses lists the permitted status values in lifecycle order.
var Statuses = []string{StatusNew, StatusTodo, StatusDoing, StatusDone, StatusDeclined}

// ValidStatus reports whether s is one of the permitted status values.
func ValidStatus(s string) bool {
	for _, v := range Statuses {
		if v == s {
			return true
		}
	}
	return false
}

// IsTerminal reports whether s is a status a task has finished in — either
// acted on or declined. It classifies status for grouping a listing and for
// the decline-reason rules.
func IsTerminal(s string) bool {
	return s == StatusDone || s == StatusDeclined
}

// Blockers returns the tasks that keep t from being marked done: those among
// all that t records a blocked-by link to and whose own status is not yet
// terminal. Declining a blocker counts as clearing it — a decision not to
// act on the blocker is still a resolution of it — so only StatusDone and
// StatusDeclined release a task it blocks. A link whose target is absent
// from all — a dangling id — is not a blocker here; `backlog validate`, not
// this check, is what reports a missing target. The result is ordered the
// same way t.Links is, for a deterministic error message.
func Blockers(t *Task, all []*Task) []*Task {
	byID := make(map[string]*Task, len(all))
	for _, other := range all {
		byID[other.ID] = other
	}
	var blockers []*Task
	for _, l := range t.Links {
		if l.Type != LinkBlockedBy {
			continue
		}
		other, ok := byID[l.ID]
		if !ok || IsTerminal(other.Status) {
			continue
		}
		blockers = append(blockers, other)
	}
	return blockers
}

// DescribeBlockers renders the reason a `set` or a PATCH refuses to mark a
// task done: which unfinished tasks it is blocked by, so the reader knows
// exactly what to finish, decline, or unlink. blockers must be non-empty.
func DescribeBlockers(blockers []*Task) string {
	names := make([]string, 0, len(blockers))
	for _, b := range blockers {
		names = append(names, fmt.Sprintf("%s (%s)", b.ID, b.Status))
	}
	noun := "task"
	if len(blockers) > 1 {
		noun = "tasks"
	}
	return fmt.Sprintf("blocked by %s %s", noun, strings.Join(names, ", "))
}

// The three permitted priorities. Priority records how bad a finding is — the
// consequence of leaving it unfixed — and not when it will be worked on, which
// is a decision for whatever planning system the project already uses.
const (
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
)

// Priorities lists the permitted priority values from most to least severe.
var Priorities = []string{PriorityHigh, PriorityMedium, PriorityLow}

// DefaultPriority is the priority a task is given when none was supplied, and
// the one a file that declares no priority is read as.
const DefaultPriority = PriorityMedium

// ValidPriority reports whether p is one of the permitted priority values.
func ValidPriority(p string) bool {
	for _, v := range Priorities {
		if v == p {
			return true
		}
	}
	return false
}

// PriorityRank orders priorities from most to least severe, for sorting. A
// value outside the permitted set ranks after low: it is reported as an error
// when the file is read, and a listing still needs a total order.
func PriorityRank(p string) int {
	for i, v := range Priorities {
		if v == p {
			return i
		}
	}
	return len(Priorities)
}

// Authors recorded in metadata.author.
const (
	AuthorAgent = "agent"
	AuthorHuman = "human"
)

// Source records where a finding was observed. Every field is optional: a
// finding not tied to a code location has no files, and a project that is not
// a git repository has no branch or commit.
type Source struct {
	Files  []string
	Branch string
	Commit string
}

// Empty reports whether the source carries nothing worth writing.
func (s Source) Empty() bool {
	return len(s.Files) == 0 && s.Branch == "" && s.Commit == ""
}

// Metadata holds the tool-owned frontmatter block. Its key set is closed: an
// unrecognised key under `metadata` is a typo, not an experiment, so it is
// reported as an error.
type Metadata struct {
	Schema  int
	Created string // RFC 3339, written once and never updated
	Author  string
	Source  Source
	Refs    []string
	// LegacyID is the sequential number the task carried before `backlog
	// migrate` gave it a random identifier, in canonical form, and empty for
	// a task that never had one. It keeps an old number written in a commit
	// message, a pull request or a link on a branch older than the migration
	// resolvable to the task it meant.
	LegacyID string
}

// MetaLegacyID is the metadata key LegacyID is written under.
const MetaLegacyID = "legacy-id"

// MetadataKeys is the closed set of keys permitted under `metadata`.
var MetadataKeys = []string{"schema", "created", "author", "source", "refs", MetaLegacyID}

// SourceKeys is the closed set of keys permitted under `metadata.source`.
var SourceKeys = []string{"files", "branch", "commit"}

// The permitted relationship types between two tasks. Each pair reads in
// both directions on purpose — Blocks/BlockedBy and Duplicates/DuplicatedBy
// — because a link is recorded on one file only (see Link), and which half
// of the pair is written is what tells a reader which direction it runs.
// Related has no counterpart: the relationship is symmetric.
const (
	LinkRelated      = "related"
	LinkBlocks       = "blocks"
	LinkBlockedBy    = "blocked-by"
	LinkDuplicates   = "duplicates"
	LinkDuplicatedBy = "duplicated-by"
)

// LinkTypes lists the permitted link types.
var LinkTypes = []string{LinkRelated, LinkBlocks, LinkBlockedBy, LinkDuplicates, LinkDuplicatedBy}

// ValidLinkType reports whether s is one of the permitted link types.
func ValidLinkType(s string) bool {
	for _, v := range LinkTypes {
		if v == s {
			return true
		}
	}
	return false
}

// Link is a typed reference from this task to another task in the same
// backlog. Unlike Refs, which point outside the backlog and are never
// resolved, a Link's ID names another task file — but recording one is still
// a one-file operation: it is written only on this task, not mirrored onto
// the target, so two agents on parallel branches never conflict over it.
// `backlog validate` is what notices a target that does not exist.
type Link struct {
	Type string
	ID   string
}

// NormalizeLinks removes duplicate (type, id) pairs while preserving the
// order the author wrote, the same way NormalizeTags does for tags.
func NormalizeLinks(links []Link) []Link {
	seen := make(map[Link]bool, len(links))
	out := make([]Link, 0, len(links))
	for _, l := range links {
		if seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out
}

// TopLevelKeys are the frontmatter keys the CLI understands and writes.
// Unlike the metadata block the top level is author-owned, so a key outside
// this set is preserved and reported only as a warning - except StatusField,
// which is understood but never written.
var TopLevelKeys = []string{"id", "title", "priority", "reason", "assignee", "tags", "links", "metadata"}

// Task is one backlog entry.
type Task struct {
	// ID is the identifier in canonical form: a random string such as
	// `k7f3a`, or a legacy number such as `7` - see NewID.
	ID    string
	Title string
	// Status is the folder the file lies in, or for a file still in the old
	// flat layout the status its frontmatter declares. It is never written
	// into the file: the folder Save picks from it is the record.
	Status   string
	Priority string
	// Reason is the prose explanation of a decline. It is present exactly
	// when Status is StatusDeclined: a decline nobody can audit is the state
	// the field exists to prevent, and a reason on a live task describes a
	// state the task is no longer in.
	Reason string
	// Assignee names who is doing the task: free text, most often a person's
	// handle. Empty means unassigned. Unlike Status or Priority it carries no
	// closed set of permitted values — who is available to work a backlog is
	// a fact about the team, not something the tool can enumerate.
	Assignee string
	Tags     []string
	// Links are typed references to other tasks in the same backlog — see
	// Link. Author-owned like Tags: a decision someone made, not something
	// the tool infers.
	Links []Link
	Meta  Metadata

	// Body is the markdown description. It may be empty.
	Body string

	// Path is the absolute path the task was read from, empty for a task that
	// has not been written yet.
	Path string

	// HasStatusField records that a file in a status folder still carries a
	// StatusField key from the previous format, and StatusFieldValue what it
	// said (empty when it was not a string). The folder decides the status
	// regardless; validate reports the field and any write drops it.
	HasStatusField   bool
	StatusFieldValue string

	// Issues collects the deviations found while reading the file. Commands
	// that only need the task ignore them; validate is what reports them.
	Issues []Issue

	// hasMeta records that the file carried a metadata block, so that a write
	// neither adds one to a file without it nor drops an empty one.
	hasMeta bool

	// front is the parsed frontmatter mapping, retained so that top-level
	// fields the CLI does not understand survive a write unchanged.
	front *yaml.Node
}

// Severity classifies an issue found while reading or checking a task.
type Severity string

const (
	// SeverityError marks a backlog that cannot be read or operated on
	// reliably.
	SeverityError Severity = "error"
	// SeverityWarning marks a backlog that is readable but violates a
	// convention.
	SeverityWarning Severity = "warning"
)

// Issue is a single deviation found while reading a task file. Parsing
// collects issues instead of failing so that a hand-edited file stays usable.
type Issue struct {
	Severity Severity
	Message  string
	// Repairable reports whether `validate --fix` can correct this
	// unambiguously.
	Repairable bool
}

// NormalizeTags removes empty entries and duplicates while preserving the
// order the author wrote.
func NormalizeTags(tags []string) []string {
	seen := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// HasTag reports whether the task carries tag, compared case-insensitively so
// that filters behave the way a person expects.
func (t *Task) HasTag(tag string) bool {
	for _, v := range t.Tags {
		if equalFold(v, tag) {
			return true
		}
	}
	return false
}

// Before reports whether a comes before b in the deterministic order every
// listing uses: oldest first by metadata.created, then by identifier. Random
// identifiers carry no order of their own, so creation time is what keeps a
// listing reading from oldest to newest the way sequential numbers once did.
// A task whose timestamp cannot be read sorts after those whose can.
func Before(a, b *Task) bool {
	ta, oka := createdTime(a)
	tb, okb := createdTime(b)
	switch {
	case oka && okb && !ta.Equal(tb):
		return ta.Before(tb)
	case oka != okb:
		return oka
	}
	return CompareIDs(a.ID, b.ID) < 0
}

func createdTime(t *Task) (time.Time, bool) {
	v, err := time.Parse(time.RFC3339Nano, t.Meta.Created)
	return v, err == nil
}

// SortByCreated orders tasks oldest first, see Before.
func SortByCreated(tasks []*Task) {
	sort.SliceStable(tasks, func(i, j int) bool { return Before(tasks[i], tasks[j]) })
}

// SortByPriorityThenCreated orders tasks from most to least severe, breaking
// ties oldest first (see Before). This is the order `list` reports. Search is
// left out of it deliberately: it keeps its own ranking by where the query
// matched.
func SortByPriorityThenCreated(tasks []*Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		ri, rj := PriorityRank(tasks[i].Priority), PriorityRank(tasks[j].Priority)
		if ri != rj {
			return ri < rj
		}
		return Before(tasks[i], tasks[j])
	})
}
