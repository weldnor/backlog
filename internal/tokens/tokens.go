// Package tokens is the one-line token grammar the TUI's capture and filter
// inputs share with the web UI's inline draft: `!high|!med|!medium|!low` for
// priority, `#tag`, `@who` and `>status`; every other word is text.
//
// ParseDraft mirrors frontend/src/tokens.ts exactly; testdata/tokens.json is
// read by the tests on both sides so the two cannot drift. ParseQuery reads
// the same tokens as a filter, where they narrow rather than set.
package tokens

import (
	"strings"

	"github.com/weldnor/backlog/internal/search"
	"github.com/weldnor/backlog/internal/task"
)

var priorityTokens = map[string]string{
	"!high":   task.PriorityHigh,
	"!med":    task.PriorityMedium,
	"!medium": task.PriorityMedium,
	"!low":    task.PriorityLow,
}

// DraftStatuses are the statuses a captured task may start in. declined is
// left out: it needs a reason, which a one-line capture has no room for.
var DraftStatuses = []string{task.StatusNew, task.StatusTodo, task.StatusDoing, task.StatusDone}

// OpenStatus is the filter-only `>open`: new, todo and doing.
const OpenStatus = "open"

// Draft is a parsed capture line. Empty fields were not given.
type Draft struct {
	Title    string
	Priority string
	Tags     []string
	Assignee string
	Status   string
}

// ParseDraft splits line on whitespace and pulls out `!priority`, `#tag`,
// `@assignee` and `>status` words. Anything else - an unknown `!foo` or
// `>foo`, a bare `#`, `@` or `>` - stays in the title. A later priority,
// assignee or status word replaces an earlier one; repeated tags are kept
// once, compared case-insensitively.
func ParseDraft(line string) Draft {
	d := Draft{Tags: []string{}}
	var title []string
	for _, word := range strings.Fields(line) {
		lower := strings.ToLower(word)
		rest := word[1:]
		switch {
		case priorityTokens[lower] != "":
			d.Priority = priorityTokens[lower]
		case word[0] == '#' && rest != "":
			if !containsFold(d.Tags, rest) {
				d.Tags = append(d.Tags, rest)
			}
		case word[0] == '@' && rest != "":
			d.Assignee = rest
		case word[0] == '>' && contains(DraftStatuses, strings.ToLower(rest)):
			d.Status = strings.ToLower(rest)
		default:
			title = append(title, word)
		}
	}
	d.Title = strings.Join(title, " ")
	return d
}

// Query is a parsed filter. Every part that is given must match: any of the
// statuses, all of the tags, any of the priorities, the assignee, and the text.
type Query struct {
	Statuses   []string
	Tags       []string
	Priorities []string
	Assignee   string
	// Text is matched the way `backlog search` matches a query: a
	// case-insensitive substring of the title, the description or a tag.
	Text string
}

// ParseQuery reads a filter line with the capture grammar, where `>status`
// also takes `declined` and `>open`, and tokens narrow instead of set.
func ParseQuery(line string) Query {
	var q Query
	var text []string
	for _, word := range strings.Fields(line) {
		lower := strings.ToLower(word)
		rest := strings.ToLower(word[1:])
		switch {
		case priorityTokens[lower] != "":
			if p := priorityTokens[lower]; !contains(q.Priorities, p) {
				q.Priorities = append(q.Priorities, p)
			}
		case word[0] == '#' && rest != "":
			if !containsFold(q.Tags, word[1:]) {
				q.Tags = append(q.Tags, word[1:])
			}
		case word[0] == '@' && rest != "":
			q.Assignee = word[1:]
		case word[0] == '>' && rest == OpenStatus:
			for _, s := range []string{task.StatusNew, task.StatusTodo, task.StatusDoing} {
				if !contains(q.Statuses, s) {
					q.Statuses = append(q.Statuses, s)
				}
			}
		case word[0] == '>' && task.ValidStatus(rest):
			if !contains(q.Statuses, rest) {
				q.Statuses = append(q.Statuses, rest)
			}
		default:
			text = append(text, word)
		}
	}
	q.Text = strings.Join(text, " ")
	return q
}

// Empty reports whether q matches every task.
func (q Query) Empty() bool {
	return len(q.Statuses) == 0 && len(q.Tags) == 0 && len(q.Priorities) == 0 && q.Assignee == "" && q.Text == ""
}

// Filter returns the tasks q matches, in the order given.
func (q Query) Filter(tasks []*task.Task) []*task.Task {
	var textHits map[*task.Task]bool
	if q.Text != "" {
		textHits = map[*task.Task]bool{}
		// A substring query cannot fail to compile.
		results, _ := search.Search(tasks, q.Text, false)
		for _, r := range results {
			textHits[r.Task] = true
		}
	}
	out := make([]*task.Task, 0, len(tasks))
	for _, t := range tasks {
		if q.matchesFields(t) && (textHits == nil || textHits[t]) {
			out = append(out, t)
		}
	}
	return out
}

// Match reports whether q matches t.
func (q Query) Match(t *task.Task) bool {
	return len(q.Filter([]*task.Task{t})) == 1
}

func (q Query) matchesFields(t *task.Task) bool {
	if len(q.Statuses) > 0 && !contains(q.Statuses, t.Status) {
		return false
	}
	if len(q.Priorities) > 0 && !contains(q.Priorities, t.Priority) {
		return false
	}
	for _, tag := range q.Tags {
		if !t.HasTag(tag) {
			return false
		}
	}
	if q.Assignee != "" && !strings.EqualFold(t.Assignee, q.Assignee) {
		return false
	}
	return true
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}
