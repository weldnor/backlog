// Package ops is the one implementation of every change to a backlog: the CLI,
// the web UI and the TUI all call it, so the three can never disagree about
// what a change is allowed to do.
//
// Each operation owns the whole sequence: re-read the task from disk, check
// the request against the task-format rules, refuse marking a task done while
// it is blocked, run the pre-hook, apply the change, save, and run the
// post-hook. Reading immediately before writing is what keeps a long-running
// caller (the TUI) from overwriting an edit made outside it since it last
// looked: a caller never hands ops a task it read earlier, only an identifier.
//
// Errors are typed (*InvalidError, *BlockedError, *HookError, ErrNoSuchTask)
// so each interface can present them its own way: a usage error and exit code,
// an HTTP status, a dialog. Hook diagnostics go to the writer each call is
// given and nowhere else.
package ops

import (
	"io"
	"strings"
	"time"

	"github.com/weldnor/backlog/internal/hooks"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// SetChange is a change to a task's workflow state: what `backlog set`
// reaches, and what fires the set hooks. A zero field leaves that part alone.
type SetChange struct {
	Status   string
	Priority string
	// Reason, when non-nil, replaces the decline reason. An empty reason is
	// only accepted where it is immediately replaced by leaving declined, or
	// refused by the rule that a declined task needs one.
	Reason *string
	// AddRefs are appended (once each); ReplaceRefs, when non-nil, replaces
	// the whole list instead. The CLI adds, the web UI's form replaces.
	AddRefs     []string
	ReplaceRefs *[]string
}

func (c *SetChange) refs() []string {
	if c.ReplaceRefs != nil {
		return *c.ReplaceRefs
	}
	return c.AddRefs
}

// EditChange is a change to a task's content: what `backlog edit`, `tag` and
// `link` reach, and what fires the edit hooks. A nil field is left alone;
// Tags and Links replace the whole list.
type EditChange struct {
	Title       *string
	Description *string
	Tags        *[]string
	Links       *[]task.Link
}

// AssignChange sets who a task is assigned to; an empty Assignee clears it.
type AssignChange struct {
	Assignee string
}

// Change is any combination of the three kinds, applied to one task in one
// write. Every pre-hook involved runs before anything is written, so a
// refusal from any of them leaves the task untouched.
type Change struct {
	Set    *SetChange
	Edit   *EditChange
	Assign *AssignChange
}

// Update re-reads task id and applies c to it.
func Update(st *store.Store, diag io.Writer, id string, c Change) (*task.Task, error) {
	return updateWith(st, diag, id, func(*task.Task) (Change, error) { return c, nil })
}

// updateWith re-reads task id and applies the change build computes from that
// fresh copy - for changes such as "add this link" that are relative to what
// the task holds now.
func updateWith(st *store.Store, diag io.Writer, id string, build func(*task.Task) (Change, error)) (*task.Task, error) {
	t, err := st.Find(id)
	if err != nil {
		return nil, err
	}
	c, err := build(t)
	if err != nil {
		return nil, err
	}
	return commit(st, diag, t, nil, c)
}

// commit applies c to t, which must have just been read from disk. all is the
// backlog t was read with, when the caller already holds it; it is read here
// only if the blocker check needs it.
func commit(st *store.Store, diag io.Writer, t *task.Task, all []*task.Task, c Change) (*task.Task, error) {
	links, err := checkChange(t, c)
	if err != nil {
		return nil, err
	}

	finalStatus := t.Status
	if c.Set != nil && c.Set.Status != "" {
		finalStatus = c.Set.Status
	}
	// A task cannot finish ahead of what it is blocked-by: that link says
	// another task's work must land first, and the only way around it is to
	// edit the link, not to race it to done. Checked against the links the
	// change leaves in place, so one that clears the blocking link in the
	// same write is not refused for it.
	if c.Set != nil && c.Set.Status == task.StatusDone {
		if all == nil {
			if all, err = st.Tasks(); err != nil {
				return nil, err
			}
		}
		if blockers := task.Blockers(&task.Task{ID: t.ID, Links: links}, all); len(blockers) > 0 {
			return nil, &BlockedError{Task: t, Blockers: blockers}
		}
	}

	// Pre-hooks see the task as it currently stands, plus what is being
	// proposed, and run before any of it is applied: a refusal leaves t
	// untouched.
	if c.Set != nil {
		if err := runPre(st, diag, hooks.PreSet, t, map[string]string{
			"BACKLOG_NEW_STATUS":   c.Set.Status,
			"BACKLOG_NEW_PRIORITY": c.Set.Priority,
			"BACKLOG_NEW_REASON":   deref(c.Set.Reason),
			"BACKLOG_NEW_REFS":     strings.Join(c.Set.refs(), ","),
		}); err != nil {
			return nil, err
		}
	}
	if c.Edit != nil {
		if err := runPre(st, diag, hooks.PreEdit, t, editEnv(c.Edit, links)); err != nil {
			return nil, err
		}
	}
	if c.Assign != nil {
		if err := runPre(st, diag, hooks.PreAssign, t, map[string]string{
			"BACKLOG_NEW_ASSIGNEE": strings.TrimSpace(c.Assign.Assignee),
		}); err != nil {
			return nil, err
		}
	}

	prevStatus, prevPriority, prevAssignee := t.Status, t.Priority, t.Assignee
	apply(t, c, finalStatus, links)
	if err := st.Save(t); err != nil {
		return nil, err
	}

	if c.Set != nil {
		hooks.Run(diag, st.Root, st.Project, hooks.PostSet, t, map[string]string{
			"BACKLOG_PREVIOUS_STATUS":   prevStatus,
			"BACKLOG_PREVIOUS_PRIORITY": prevPriority,
		})
	}
	if c.Edit != nil {
		hooks.Run(diag, st.Root, st.Project, hooks.PostEdit, t, nil)
	}
	if c.Assign != nil {
		hooks.Run(diag, st.Root, st.Project, hooks.PostAssign, t, map[string]string{
			"BACKLOG_PREVIOUS_ASSIGNEE": prevAssignee,
		})
	}
	return t, nil
}

// checkChange validates c against t's would-be resulting state, without
// touching t, and returns the links t will carry afterwards.
func checkChange(t *task.Task, c Change) ([]task.Link, error) {
	links := t.Links
	if e := c.Edit; e != nil {
		if e.Title != nil && strings.TrimSpace(*e.Title) == "" {
			return nil, invalid(RuleTitleRequired, t, "title must not be empty")
		}
		if e.Links != nil {
			parsed, err := checkLinks(t, *e.Links)
			if err != nil {
				return nil, err
			}
			links = parsed
		}
	}

	s := c.Set
	if s == nil {
		return links, nil
	}
	if s.Status != "" && !task.ValidStatus(s.Status) {
		return nil, invalid(RuleUnknownStatus, t, "unknown status %q, expected one of %s", s.Status, strings.Join(task.Statuses, ", "))
	}
	if s.Priority != "" && !task.ValidPriority(s.Priority) {
		return nil, invalid(RuleUnknownPriority, t, "unknown priority %q, expected one of %s", s.Priority, strings.Join(task.Priorities, ", "))
	}
	if err := checkRefs(t, s.refs()); err != nil {
		return nil, err
	}

	finalStatus := t.Status
	if s.Status != "" {
		finalStatus = s.Status
	}
	// A reason on a task that will not be declined describes a state the task
	// is not in; refuse it rather than write a reason that silently stops
	// meaning anything.
	if s.Reason != nil && strings.TrimSpace(*s.Reason) != "" && finalStatus != task.StatusDeclined {
		return nil, invalid(RuleReasonNotDeclined, t, "reason applies only to a %s task", task.StatusDeclined)
	}
	// A decline nobody can audit is the state the status exists to
	// eliminate, so the reason is required rather than merely encouraged.
	if finalStatus == task.StatusDeclined && strings.TrimSpace(finalReason(t, s, finalStatus)) == "" {
		return nil, invalid(RuleDeclineNeedsReason, t, "declining a task requires a reason, so that the decision can be read later")
	}
	return links, nil
}

// finalReason is the reason t will carry once s is applied.
func finalReason(t *task.Task, s *SetChange, finalStatus string) string {
	reason := t.Reason
	// Leaving declined drops the reason: it describes a state the task is no
	// longer in, and git keeps what it said.
	if t.Status == task.StatusDeclined && finalStatus != task.StatusDeclined {
		reason = ""
	}
	if s.Reason != nil {
		reason = *s.Reason
	}
	return reason
}

func apply(t *task.Task, c Change, finalStatus string, links []task.Link) {
	if s := c.Set; s != nil {
		t.Reason = finalReason(t, s, finalStatus)
		t.Status = finalStatus
		if s.Priority != "" {
			t.Priority = s.Priority
		}
		if s.ReplaceRefs != nil {
			t.Meta.Refs = append(make([]string, 0, len(*s.ReplaceRefs)), *s.ReplaceRefs...)
		}
		for _, ref := range s.AddRefs {
			t.AddRef(ref)
		}
	}
	if e := c.Edit; e != nil {
		if e.Title != nil {
			t.Title = strings.TrimSpace(*e.Title)
		}
		if e.Description != nil {
			t.SetBody(*e.Description)
		}
		if e.Tags != nil {
			t.Tags = task.NormalizeTags(*e.Tags)
		}
		if e.Links != nil {
			t.Links = links
		}
	}
	if c.Assign != nil {
		t.Assignee = strings.TrimSpace(c.Assign.Assignee)
	}
}

// editEnv describes a proposed content change to a pre-edit hook. Each
// variable holds the proposed value, or is empty when that field is not
// being changed.
func editEnv(e *EditChange, links []task.Link) map[string]string {
	env := map[string]string{
		"BACKLOG_NEW_TITLE":       deref(e.Title),
		"BACKLOG_NEW_DESCRIPTION": deref(e.Description),
		"BACKLOG_NEW_TAGS":        "",
		"BACKLOG_NEW_LINKS":       "",
	}
	if e.Tags != nil {
		env["BACKLOG_NEW_TAGS"] = strings.Join(task.NormalizeTags(*e.Tags), ",")
	}
	if e.Links != nil {
		env["BACKLOG_NEW_LINKS"] = strings.Join(LinkStrings(links), ",")
	}
	return env
}

func checkLinks(t *task.Task, raw []task.Link) ([]task.Link, error) {
	out := make([]task.Link, 0, len(raw))
	for _, l := range raw {
		if !task.ValidLinkType(l.Type) {
			return nil, invalid(RuleUnknownLinkType, t, "unknown link type %q, expected one of %s", l.Type, strings.Join(task.LinkTypes, ", "))
		}
		id, ok := task.NormalizeID(l.ID)
		if !ok {
			return nil, invalid(RuleBadLinkTarget, t, "link %s:%s is not a task identifier", l.Type, l.ID)
		}
		if t != nil && t.ID != "" && id == t.ID {
			return nil, invalid(RuleSelfLink, t, "task %s cannot link to itself", t.ID)
		}
		out = append(out, task.Link{Type: l.Type, ID: id})
	}
	return task.NormalizeLinks(out), nil
}

func checkRefs(t *task.Task, refs []string) error {
	for _, ref := range refs {
		if strings.TrimSpace(ref) == "" {
			return invalid(RuleEmptyRef, t, "a reference may not be empty")
		}
	}
	return nil
}

func runPre(st *store.Store, diag io.Writer, event string, t *task.Task, extra map[string]string) error {
	if err := hooks.RunPre(diag, st.Root, st.Project, event, t, extra); err != nil {
		return &HookError{Event: event, Err: err}
	}
	return nil
}

// LinkStrings renders links in "type:id" form, the shape hooks and the CLI
// use for them.
func LinkStrings(links []task.Link) []string {
	out := make([]string, 0, len(links))
	for _, l := range links {
		out = append(out, l.Type+":"+l.ID)
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// SetStatus moves task id to status. Moving into declined needs a reason the
// task does not have yet, so use Decline for that.
func SetStatus(st *store.Store, diag io.Writer, id string, status string) (*task.Task, error) {
	return Update(st, diag, id, Change{Set: &SetChange{Status: status}})
}

// SetPriority changes task id's priority and nothing else.
func SetPriority(st *store.Store, diag io.Writer, id string, priority string) (*task.Task, error) {
	return Update(st, diag, id, Change{Set: &SetChange{Priority: priority}})
}

// Decline moves task id to declined with the given reason, which must not be
// empty.
func Decline(st *store.Store, diag io.Writer, id string, reason string) (*task.Task, error) {
	return Update(st, diag, id, Change{Set: &SetChange{Status: task.StatusDeclined, Reason: &reason}})
}

// ReviseReason rewrites the reason of a task that is already declined.
func ReviseReason(st *store.Store, diag io.Writer, id string, reason string) (*task.Task, error) {
	return Update(st, diag, id, Change{Set: &SetChange{Reason: &reason}})
}

// AddRefs attaches free-form references to task id, each once.
func AddRefs(st *store.Store, diag io.Writer, id string, refs ...string) (*task.Task, error) {
	return Update(st, diag, id, Change{Set: &SetChange{AddRefs: refs}})
}

// Edit changes task id's title, description, tags or links.
func Edit(st *store.Store, diag io.Writer, id string, e EditChange) (*task.Task, error) {
	return Update(st, diag, id, Change{Edit: &e})
}

// Assign sets who task id is assigned to; an empty assignee unassigns it.
func Assign(st *store.Store, diag io.Writer, id string, assignee string) (*task.Task, error) {
	return Update(st, diag, id, Change{Assign: &AssignChange{Assignee: assignee}})
}

// LinkAdd records link on task id, keeping every link it already has. It is
// relative to the task as it is on disk now, so two callers adding different
// links do not overwrite each other.
func LinkAdd(st *store.Store, diag io.Writer, id string, link task.Link) (*task.Task, error) {
	return updateWith(st, diag, id, func(t *task.Task) (Change, error) {
		links := append(append([]task.Link{}, t.Links...), link)
		return Change{Edit: &EditChange{Links: &links}}, nil
	})
}

// LinkRemove drops link from task id, if it is there, keeping the rest.
func LinkRemove(st *store.Store, diag io.Writer, id string, link task.Link) (*task.Task, error) {
	return updateWith(st, diag, id, func(t *task.Task) (Change, error) {
		links := make([]task.Link, 0, len(t.Links))
		for _, l := range t.Links {
			if l.Type == link.Type && l.ID == link.ID {
				continue
			}
			links = append(links, l)
		}
		return Change{Edit: &EditChange{Links: &links}}, nil
	})
}

// AddRequest is a task to create, with the fields `backlog add` accepts.
type AddRequest struct {
	Title       string
	Description string
	Tags        []string
	Files       []string
	Refs        []string
	Links       []task.Link
	// Author is task.AuthorAgent or task.AuthorHuman; empty means agent.
	Author string
	// Priority is empty for task.DefaultPriority.
	Priority string
	Assignee string
	// Status is empty for task.StatusNew. A declined task needs Reason.
	Status string
	Reason string
}

// Add creates a task, recording the current git branch and commit as where it
// was observed.
func Add(st *store.Store, diag io.Writer, req AddRequest) (*task.Task, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, invalid(RuleTitleRequired, nil, "a title is required")
	}
	author := req.Author
	if author == "" {
		author = task.AuthorAgent
	}
	if author != task.AuthorAgent && author != task.AuthorHuman {
		return nil, invalid(RuleUnknownAuthor, nil, "author must be %s or %s", task.AuthorAgent, task.AuthorHuman)
	}
	priority := req.Priority
	if priority == "" {
		priority = task.DefaultPriority
	}
	if !task.ValidPriority(priority) {
		return nil, invalid(RuleUnknownPriority, nil, "unknown priority %q, expected one of %s", priority, strings.Join(task.Priorities, ", "))
	}
	status := req.Status
	if status == "" {
		status = task.StatusNew
	}
	if !task.ValidStatus(status) {
		return nil, invalid(RuleUnknownStatus, nil, "unknown status %q, expected one of %s", status, strings.Join(task.Statuses, ", "))
	}
	if strings.TrimSpace(req.Reason) != "" && status != task.StatusDeclined {
		return nil, invalid(RuleReasonNotDeclined, nil, "reason applies only to a %s task", task.StatusDeclined)
	}
	if status == task.StatusDeclined && strings.TrimSpace(req.Reason) == "" {
		return nil, invalid(RuleDeclineNeedsReason, nil, "declining a task requires a reason, so that the decision can be read later")
	}
	if err := checkRefs(nil, req.Refs); err != nil {
		return nil, err
	}
	links, err := checkLinks(nil, req.Links)
	if err != nil {
		return nil, err
	}
	if status == task.StatusDone {
		all, err := st.Tasks()
		if err != nil {
			return nil, err
		}
		if blockers := task.Blockers(&task.Task{Links: links}, all); len(blockers) > 0 {
			return nil, &BlockedError{Task: &task.Task{Title: title}, Blockers: blockers}
		}
	}

	t := task.New(title, req.Description, req.Tags, req.Files, req.Refs, author, priority, store.Provenance(st.Project), time.Now())
	t.Links = links
	t.Assignee = strings.TrimSpace(req.Assignee)
	t.Status = status
	t.Reason = req.Reason
	// t has no id or file yet: those are claimed atomically as part of the
	// write itself, so a pre-add hook necessarily runs before either exists.
	if err := runPre(st, diag, hooks.PreAdd, t, nil); err != nil {
		return nil, err
	}
	if err := st.Create(t); err != nil {
		return nil, err
	}
	hooks.Run(diag, st.Root, st.Project, hooks.PostAdd, t, nil)
	return t, nil
}

// Remove deletes task id.
func Remove(st *store.Store, diag io.Writer, id string) (*task.Task, error) {
	t, err := st.Find(id)
	if err != nil {
		return nil, err
	}
	if err := runPre(st, diag, hooks.PreRemove, t, nil); err != nil {
		return nil, err
	}
	if _, err := st.Remove(t.ID); err != nil {
		return nil, err
	}
	hooks.Run(diag, st.Root, st.Project, hooks.PostRemove, t, nil)
	return t, nil
}

// TagRemove removes tag name, compared case-insensitively, from every task
// carrying it, and returns the tasks it changed.
func TagRemove(st *store.Store, diag io.Writer, name string) ([]*task.Task, error) {
	if strings.TrimSpace(name) == "" {
		return nil, invalid(RuleEmptyTagName, nil, "a tag name is required")
	}
	return updateTags(st, diag, func(t *task.Task) ([]string, bool) {
		if !t.HasTag(name) {
			return nil, false
		}
		return withoutTag(t.Tags, name), true
	})
}

// TagRename renames tag oldName to newName on every task carrying it, and
// returns the tasks it changed.
func TagRename(st *store.Store, diag io.Writer, oldName, newName string) ([]*task.Task, error) {
	if strings.TrimSpace(oldName) == "" || strings.TrimSpace(newName) == "" {
		return nil, invalid(RuleEmptyTagName, nil, "a tag name may not be empty")
	}
	return updateTags(st, diag, func(t *task.Task) ([]string, bool) {
		if !t.HasTag(oldName) {
			return nil, false
		}
		// NormalizeTags drops the duplicate this creates when a task already
		// carries newName under a different case, or both spellings at once.
		return task.NormalizeTags(append(withoutTag(t.Tags, oldName), newName)), true
	})
}

// updateTags applies mutate to every task in the store, in ascending
// identifier order, saving and collecting those it reports changing. A tag
// change is content, so each changed task fires the edit hooks. A refusal
// aborts the rest: tasks already saved stay changed, the way a failed save
// already leaves the loop.
func updateTags(st *store.Store, diag io.Writer, mutate func(*task.Task) ([]string, bool)) ([]*task.Task, error) {
	all, err := st.Tasks()
	if err != nil {
		return nil, err
	}
	tasks := append([]*task.Task{}, all...)
	task.SortByCreated(tasks)
	var changed []*task.Task
	for _, t := range tasks {
		newTags, ok := mutate(t)
		if !ok {
			continue
		}
		if _, err := commit(st, diag, t, all, Change{Edit: &EditChange{Tags: &newTags}}); err != nil {
			return nil, err
		}
		changed = append(changed, t)
	}
	return changed, nil
}

func withoutTag(tags []string, name string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.EqualFold(t, name) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// Describe is a one-line summary of t for a confirmation or a toast.
func Describe(t *task.Task) string {
	return task.DisplayID(t.ID) + "  " + t.Title
}
