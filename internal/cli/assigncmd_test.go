package cli

import (
	"strings"
	"testing"
)

func TestAssignSetsAssignee(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "One")

	out := h.mustRun("assign", "t0001", "alice")
	if !strings.Contains(out, "assigned t0001") || !strings.Contains(out, "alice") {
		t.Errorf("output = %q", out)
	}

	var view TaskView
	decode(t, h.mustRun("show", "t0001", "--json"), &view)
	if view.Assignee != "alice" {
		t.Errorf("assignee = %q, want alice", view.Assignee)
	}
}

func TestAssignClearUnassigns(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "One")
	h.mustRun("assign", "t0001", "alice")

	out := h.mustRun("assign", "t0001", "--clear")
	if !strings.Contains(out, "unassigned t0001") {
		t.Errorf("output = %q", out)
	}

	var view TaskView
	decode(t, h.mustRun("show", "t0001", "--json"), &view)
	if view.Assignee != "" {
		t.Errorf("assignee = %q, want empty", view.Assignee)
	}
}

func TestAssignRequiresAssigneeOrClear(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "One")

	code, _, errOut := h.run("assign", "t0001")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr = %q", code, errOut)
	}
}

func TestAssignRejectsEmptyAssignee(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "One")

	code, _, errOut := h.run("assign", "t0001", "  ")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr = %q", code, errOut)
	}
}

func TestListFiltersByAssignee(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "One")
	h.mustRun("add", "Two")
	h.mustRun("assign", "t0001", "alice")
	h.mustRun("assign", "t0002", "bob")

	var views []TaskView
	decode(t, h.mustRun("list", "--assignee", "alice", "--json"), &views)
	if len(views) != 1 || views[0].ID != "t0001" {
		t.Errorf("views = %+v, want just task 1", views)
	}

	// Case-insensitive, matching the tag and priority filters.
	decode(t, h.mustRun("list", "--assignee", "ALICE", "--json"), &views)
	if len(views) != 1 || views[0].ID != "t0001" {
		t.Errorf("views = %+v, want just task 1", views)
	}
}
