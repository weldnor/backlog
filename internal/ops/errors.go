package ops

import (
	"errors"
	"fmt"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
)

// ErrNoSuchTask reports that the task a change names does not exist (any
// more). It is store.ErrNoSuchTask, so errors.Is works across both packages
// and the message is the one every interface already prints.
var ErrNoSuchTask = store.ErrNoSuchTask

// ErrInvalid is what every *InvalidError matches with errors.Is: the change
// itself is not allowed, whatever the state of the hooks or the store.
var ErrInvalid = errors.New("invalid change")

// ErrHookRefused is what every *HookError matches with errors.Is.
var ErrHookRefused = errors.New("refused by a pre-hook")

// ErrBlockedDone is what every *BlockedError matches with errors.Is.
var ErrBlockedDone = errors.New("blocked")

// Rule names the rule an *InvalidError broke, so an interface that words a
// rule its own way (the CLI names its flags) can tell which one it was
// without matching on the message.
type Rule string

const (
	RuleTitleRequired      Rule = "title-required"
	RuleUnknownStatus      Rule = "unknown-status"
	RuleUnknownPriority    Rule = "unknown-priority"
	RuleUnknownAuthor      Rule = "unknown-author"
	RuleEmptyRef           Rule = "empty-ref"
	RuleUnknownLinkType    Rule = "unknown-link-type"
	RuleBadLinkTarget      Rule = "bad-link-target"
	RuleSelfLink           Rule = "self-link"
	RuleReasonNotDeclined  Rule = "reason-not-declined"
	RuleDeclineNeedsReason Rule = "decline-needs-reason"
	RuleEmptyTagName       Rule = "empty-tag-name"
)

// InvalidError is a change refused by one of the task-format rules before any
// hook ran or anything was written.
type InvalidError struct {
	Rule Rule
	// Task is the task the change was for, nil for a task not yet created.
	Task *task.Task
	Msg  string
}

func (e *InvalidError) Error() string        { return e.Msg }
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(rule Rule, t *task.Task, format string, args ...any) error {
	return &InvalidError{Rule: rule, Task: t, Msg: fmt.Sprintf(format, args...)}
}

// BlockedError refuses marking a task done while a task it is blocked-by is
// neither done nor declined. Blockers is in the order the task records its
// links, so a dialog can name and act on each one.
type BlockedError struct {
	Task     *task.Task
	Blockers []*task.Task
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("task %s cannot be marked done: %s; finish, decline, or unlink it first",
		e.Task.ID, task.DescribeBlockers(e.Blockers))
}

func (e *BlockedError) Is(target error) bool { return target == ErrBlockedDone }

// HookError is a change a pre-hook declined, or that a pre-hook which exists
// but could not be run blocked. Whatever the hook printed has already gone to
// the diagnostics writer; Err is the one-line reason.
type HookError struct {
	Event string
	Err   error
}

func (e *HookError) Error() string        { return e.Err.Error() }
func (e *HookError) Unwrap() error        { return e.Err }
func (e *HookError) Is(target error) bool { return target == ErrHookRefused }
