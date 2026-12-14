package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/weldnor/backlog/internal/task"
)

type harness struct {
	t   *testing.T
	dir string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	t.Cleanup(task.UseSequentialIDsForTest())
	return &harness{t: t, dir: t.TempDir()}
}

// num turns an identifier a test created, t0003, back into the number of
// the task, 3, so that tests can state orders as lists of numbers.
func num(id string) string {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "t"))
	if err != nil {
		return id
	}
	return strconv.Itoa(n)
}

// run invokes the CLI exactly as the process entry point does, so that the
// output convention — data on stdout, diagnostics on stderr — is what is
// actually under test.
func (h *harness) run(args ...string) (int, string, string) {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(Env{Stdout: &stdout, Stderr: &stderr, Dir: h.dir}, args)
	return code, stdout.String(), stderr.String()
}

func (h *harness) mustRun(args ...string) string {
	h.t.Helper()
	code, stdout, stderr := h.run(args...)
	if code != 0 {
		h.t.Fatalf("backlog %v exited %d: %s", args, code, stderr)
	}
	return stdout
}

func (h *harness) initBacklog() {
	h.t.Helper()
	h.mustRun("init")
}

func (h *harness) path(parts ...string) string {
	return filepath.Join(append([]string{h.dir}, parts...)...)
}

// taskPath is where a task file in the given status lives:
// .backlog/tasks/<status>/<name>.
func (h *harness) taskPath(status, name string) string {
	return h.path(".backlog", "tasks", status, name)
}

func TestHelpListsEveryCommand(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{}, {"--help"}, {"-h"}, {"help"}} {
		code, stdout, stderr := h.run(args...)
		if code != 0 {
			t.Errorf("backlog %v exited %d", args, code)
		}
		if stderr != "" {
			t.Errorf("backlog %v wrote to stderr: %q", args, stderr)
		}
		for _, name := range []string{"init", "add", "list", "search", "show", "set", "rm", "validate"} {
			if !strings.Contains(stdout, name) {
				t.Errorf("backlog %v does not list %q", args, name)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	h := newHarness(t)
	for _, arg := range []string{"--version", "-v", "version"} {
		code, stdout, stderr := h.run(arg)
		if code != 0 {
			t.Errorf("backlog %s exited %d: %s", arg, code, stderr)
		}
		if !strings.HasPrefix(stdout, "backlog "+Version) {
			t.Errorf("backlog %s printed %q, want it to start with %q", arg, stdout, "backlog "+Version)
		}
	}

	if got := h.mustRun("version", "--short"); got != Version+"\n" {
		t.Errorf("version --short printed %q, want %q", got, Version+"\n")
	}

	var b BuildInfo
	if err := json.Unmarshal([]byte(h.mustRun("version", "--json")), &b); err != nil {
		t.Fatalf("version --json is not JSON: %v", err)
	}
	if b.Version != Version || b.Go == "" {
		t.Errorf("version --json = %+v, want version %q and a Go version", b, Version)
	}

	if code, _, _ := h.run("version", "extra"); code != 2 {
		t.Errorf("version with an operand exited %d, want 2", code)
	}
}

func TestBuildInfoString(t *testing.T) {
	for _, tc := range []struct {
		b    BuildInfo
		want string
	}{
		{BuildInfo{Version: "1.2.3"}, "backlog 1.2.3"},
		{
			BuildInfo{Version: "1.2.3", Commit: "b1f63b1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Time: "2026-12-14T10:00:00Z", Modified: true},
			"backlog 1.2.3 (b1f63b1aaaaa, 2026-12-14T10:00:00Z, modified)",
		},
	} {
		if got := tc.b.String(); got != tc.want {
			t.Errorf("%+v.String() = %q, want %q", tc.b, got, tc.want)
		}
	}
}

// Diagnostics never touch the data stream, so a caller can pipe stdout without
// having to filter it.
func TestUnknownCommandGoesToStderr(t *testing.T) {
	h := newHarness(t)
	code, stdout, stderr := h.run("frobnicate")
	if code == 0 {
		t.Error("an unknown command exited zero")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want it empty", stdout)
	}
	if !strings.Contains(stderr, "frobnicate") {
		t.Errorf("stderr = %q, want it to name the command", stderr)
	}
}

func TestCommandsFailWithoutABacklog(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{
		{"list"}, {"add", "x"}, {"show", "t0001"}, {"set", "t0001", "done"}, {"rm", "t0001"}, {"search", "x"}, {"validate"},
	} {
		code, stdout, stderr := h.run(args...)
		if code == 0 {
			t.Errorf("backlog %v succeeded without a backlog", args)
		}
		if stdout != "" {
			t.Errorf("backlog %v wrote %q to stdout", args, stdout)
		}
		if !strings.Contains(stderr, "no backlog found") {
			t.Errorf("backlog %v said %q, want it to explain that no backlog was found", args, stderr)
		}
	}
}

func TestInit(t *testing.T) {
	h := newHarness(t)
	stdout := h.mustRun("init")
	if !strings.Contains(stdout, ".backlog") {
		t.Errorf("init did not report where the backlog was created: %q", stdout)
	}
	if info, err := os.Stat(h.path(filepath.FromSlash(".backlog/tasks"))); err != nil || !info.IsDir() {
		t.Errorf(".backlog/tasks was not created: %v", err)
	}
	for _, status := range task.Statuses {
		if info, err := os.Stat(h.path(".backlog", "tasks", status)); err != nil || !info.IsDir() {
			t.Errorf(".backlog/tasks/%s was not created: %v", status, err)
		}
	}
	if _, err := os.Stat(h.path(filepath.FromSlash(".backlog/archive"))); !os.IsNotExist(err) {
		t.Errorf(".backlog/archive should not be created, stat err = %v", err)
	}
}

// A backlog written before tasks were split into status folders keeps
// working, but every command says so until the files are moved.
func TestOldFlatLayoutIsReadAndWarnedAbout(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "An old finding")
	h.mustRun("set", "t0001", "todo")
	// A file from that era recorded its status in the frontmatter, which is
	// the only place an old-layout file's status can come from.
	data, err := os.ReadFile(h.taskPath("todo", "t0001-an-old-finding.md"))
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(string(data), "title: An old finding\n", "title: An old finding\nstatus: todo\n", 1)
	if err := os.WriteFile(h.path(".backlog", "tasks", "t0001-an-old-finding.md"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(h.taskPath("todo", "t0001-an-old-finding.md")); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := h.run("list", "--json")
	if code != 0 {
		t.Fatalf("list exited %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "An old finding") {
		t.Errorf("the old-layout task was not listed: %s", stdout)
	}
	if !strings.Contains(stderr, "old layout") || !strings.Contains(stderr, "validate --fix") {
		t.Errorf("stderr = %q, want a warning about the old layout naming the fix", stderr)
	}

	// validate reports each file itself, so it does not repeat the warning.
	code, stdout, stderr = h.run("validate")
	if code != 0 {
		t.Errorf("the old layout failed validation: %s%s", stdout, stderr)
	}
	if !strings.Contains(stdout, "old file layout") {
		t.Errorf("validate did not report the old-layout file:\n%s", stdout)
	}
	if strings.Contains(stderr, "old layout") {
		t.Errorf("validate repeated the generic warning: %q", stderr)
	}

	h.mustRun("validate", "--fix")
	if _, err := os.Stat(h.taskPath("todo", "t0001-an-old-finding.md")); err != nil {
		t.Errorf("--fix did not move the task into tasks/todo/: %v", err)
	}
	if _, _, stderr := h.run("list"); strings.Contains(stderr, "old layout") {
		t.Errorf("the warning survived the move: %q", stderr)
	}
}

func TestInitLeavesExistingTasksAlone(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "An existing finding", "--description", "with a body")

	path := h.taskPath("new", "t0001-an-existing-finding.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	h.mustRun("init")

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the task did not survive a second init: %v", err)
	}
	if string(after) != string(before) {
		t.Error("a second init changed an existing task")
	}
}

func TestAddMinimalCapture(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	stdout := h.mustRun("add", "Race in session cache")
	if !strings.Contains(stdout, "001") {
		t.Errorf("the identifier was not reported: %q", stdout)
	}

	var got TaskView
	decode(t, h.mustRun("show", "t0001", "--json"), &got)
	if got.Status != "new" {
		t.Errorf("Status = %q, want new", got.Status)
	}
	if len(got.Tags) != 0 {
		t.Errorf("Tags = %v, want none", got.Tags)
	}
	if got.Description != "" {
		t.Errorf("Description = %q, want it empty", got.Description)
	}
}

func TestAddFullCapture(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "Race in session cache",
		"--description", "Two goroutines write the map.",
		"--tag", "bug", "--tag", "concurrency",
		"--file", "internal/session/cache.go", "--file", "internal/session/store.go")

	var got TaskView
	decode(t, h.mustRun("show", "t0001", "--json"), &got)
	if got.Title != "Race in session cache" {
		t.Errorf("Title = %q", got.Title)
	}
	if got.Description != "Two goroutines write the map." {
		t.Errorf("Description = %q", got.Description)
	}
	if strings.Join(got.Tags, ",") != "bug,concurrency" {
		t.Errorf("Tags = %v", got.Tags)
	}
	if strings.Join(got.Metadata.Source.Files, ",") != "internal/session/cache.go,internal/session/store.go" {
		t.Errorf("Source.Files = %v", got.Metadata.Source.Files)
	}
}

func TestAddRejectsAnEmptyTitle(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	for _, args := range [][]string{{"add"}, {"add", ""}, {"add", "--title", "   "}} {
		code, stdout, stderr := h.run(args...)
		if code == 0 {
			t.Errorf("backlog %v succeeded", args)
		}
		if stdout != "" {
			t.Errorf("backlog %v wrote %q to stdout", args, stdout)
		}
		if !strings.Contains(stderr, "title") {
			t.Errorf("backlog %v said %q, want it to name the problem", args, stderr)
		}
	}
	// Nothing was created along the way.
	var created []string
	err := filepath.WalkDir(h.path(".backlog", "tasks"), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			created = append(created, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 0 {
		t.Errorf("a failed add created %v", created)
	}
}

// Capture has to cost one command; a prompt in the middle of it would strand an
// agent with no terminal.
func TestAddNeverReadsStandardInput(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()

	saved := os.Stdin
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = devNull
	defer func() {
		os.Stdin = saved
		devNull.Close()
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.mustRun("add", "A finding captured with no terminal")
	}()
	<-done

	if _, err := os.Stat(h.taskPath("new", "t0001-a-finding-captured-with-no-terminal.md")); err != nil {
		t.Errorf("the task was not created: %v", err)
	}
}

func TestList(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "First finding", "--tag", "bug")
	h.mustRun("add", "Second finding", "--tag", "flake")
	h.mustRun("add", "Third finding", "--tag", "bug")
	h.mustRun("set", "t0001", "todo")
	h.mustRun("set", "t0002", "doing")
	h.mustRun("set", "t0003", "done")

	t.Run("default scope covers every status", func(t *testing.T) {
		var got []TaskView
		decode(t, h.mustRun("list", "--json"), &got)
		if ids := idsOf(got); strings.Join(ids, ",") != "1,2,3" {
			t.Errorf("ids = %v, want every task", ids)
		}
	})

	t.Run("a status subcommand narrows to one status", func(t *testing.T) {
		var got []TaskView
		decode(t, h.mustRun("list", "done", "--json"), &got)
		if len(got) != 1 || got[0].ID != "t0003" {
			t.Errorf("got %v, want only task 3", idsOf(got))
		}
	})

	t.Run("a subcommand and a tag filter combine", func(t *testing.T) {
		var got []TaskView
		decode(t, h.mustRun("list", "done", "--tag", "bug", "--json"), &got)
		if len(got) != 1 || got[0].ID != "t0003" {
			t.Errorf("got %v, want only task 3", idsOf(got))
		}
	})

	t.Run("an unknown subcommand is rejected", func(t *testing.T) {
		code, _, stderr := h.run("list", "blocked")
		if code == 0 {
			t.Error("an unknown subcommand was accepted")
		}
		if !strings.Contains(stderr, "todo, doing, done") {
			t.Errorf("stderr = %q, want the permitted values", stderr)
		}
	})

	t.Run("--status is gone", func(t *testing.T) {
		if code, _, _ := h.run("list", "--status", "done"); code == 0 {
			t.Error("list still accepts --status")
		}
		if code, _, _ := h.run("list", "--all"); code == 0 {
			t.Error("list still accepts --all")
		}
	})

	t.Run("an empty result is not a failure", func(t *testing.T) {
		code, stdout, _ := h.run("list", "--tag", "nonexistent")
		if code != 0 {
			t.Errorf("exit = %d, want 0", code)
		}
		if !strings.Contains(stdout, "no tasks matched") {
			t.Errorf("stdout = %q, want it to say nothing matched", stdout)
		}
	})

	t.Run("human output groups by status", func(t *testing.T) {
		stdout := h.mustRun("list")
		todo := strings.Index(stdout, "todo")
		doing := strings.Index(stdout, "doing")
		done := strings.Index(stdout, "done")
		if todo < 0 || doing < 0 || done < 0 {
			t.Fatalf("output is not grouped by status:\n%s", stdout)
		}
		if !(todo < doing && doing < done) {
			t.Errorf("groups are out of lifecycle order:\n%s", stdout)
		}
	})

	t.Run("listing is deterministic", func(t *testing.T) {
		first := h.mustRun("list", "--json")
		for i := 0; i < 3; i++ {
			if got := h.mustRun("list", "--json"); got != first {
				t.Fatalf("run %d differed:\n%s\n%s", i, got, first)
			}
		}
	})
}

func TestShow(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "An active task", "--description", "the body")
	h.mustRun("add", "An archived task")
	h.mustRun("set", "t0002", "done")

	t.Run("an active task", func(t *testing.T) {
		stdout := h.mustRun("show", "t0001")
		for _, want := range []string{"An active task", "new", "the body"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("output does not contain %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("an archived task", func(t *testing.T) {
		stdout := h.mustRun("show", "t0002")
		if !strings.Contains(stdout, "An archived task") {
			t.Errorf("an archived task was not found:\n%s", stdout)
		}
	})

	t.Run("an unknown identifier", func(t *testing.T) {
		code, stdout, stderr := h.run("show", "t0099")
		if code == 0 {
			t.Error("an unknown identifier exited zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want it empty", stdout)
		}
		if !strings.Contains(stderr, "no such task") {
			t.Errorf("stderr = %q", stderr)
		}
	})
}

func TestSet(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "A travelling task")

	t.Run("doing moves the file into the doing folder", func(t *testing.T) {
		h.mustRun("set", "t0001", "doing")
		if _, err := os.Stat(h.taskPath("doing", "t0001-a-travelling-task.md")); err != nil {
			t.Errorf("the task is not in tasks/doing/: %v", err)
		}
		if _, err := os.Stat(h.taskPath("new", "t0001-a-travelling-task.md")); !os.IsNotExist(err) {
			t.Error("the old file was left in tasks/new/")
		}
	})

	t.Run("setting the status it already has succeeds", func(t *testing.T) {
		code, _, stderr := h.run("set", "t0001", "doing")
		if code != 0 {
			t.Errorf("exit = %d: %s", code, stderr)
		}
		var got TaskView
		decode(t, h.mustRun("show", "t0001", "--json"), &got)
		if got.Status != "doing" {
			t.Errorf("Status = %q", got.Status)
		}
	})

	t.Run("done moves the file and records the reference", func(t *testing.T) {
		h.mustRun("set", "t0001", "done", "--ref", "openspec:add-auth")
		if _, err := os.Stat(h.taskPath("done", "t0001-a-travelling-task.md")); err != nil {
			t.Errorf("a done task is not in tasks/done/: %v", err)
		}
		var got TaskView
		decode(t, h.mustRun("show", "t0001", "--json"), &got)
		if strings.Join(got.Metadata.Refs, ",") != "openspec:add-auth" {
			t.Errorf("Refs = %v", got.Metadata.Refs)
		}
	})

	t.Run("back out of done moves the file back", func(t *testing.T) {
		h.mustRun("set", "t0001", "todo")
		if _, err := os.Stat(h.taskPath("todo", "t0001-a-travelling-task.md")); err != nil {
			t.Errorf("the task is not in tasks/todo/: %v", err)
		}
		if _, err := os.Stat(h.taskPath("done", "t0001-a-travelling-task.md")); !os.IsNotExist(err) {
			t.Error("the old file was left in tasks/done/")
		}
	})

	t.Run("an invalid status changes nothing", func(t *testing.T) {
		before := readTaskFile(t, h.taskPath("todo", "t0001-a-travelling-task.md"))
		code, stdout, stderr := h.run("set", "t0001", "blocked")
		if code == 0 {
			t.Error("an invalid status was accepted")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want it empty", stdout)
		}
		if !strings.Contains(stderr, "todo, doing, done") {
			t.Errorf("stderr = %q, want the permitted values listed", stderr)
		}
		if after := readTaskFile(t, h.taskPath("todo", "t0001-a-travelling-task.md")); after != before {
			t.Error("the task was modified by a rejected status")
		}
	})

	t.Run("an unknown task", func(t *testing.T) {
		if code, _, _ := h.run("set", "t0099", "done"); code == 0 {
			t.Error("setting an unknown task exited zero")
		}
	})
}

func TestSetRejectsDoneWhileBlocked(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "the blocker")
	h.mustRun("add", "the blocked task")
	h.mustRun("link", "add", "t0002", "blocked-by", "t0001")

	t.Run("cannot be marked done while the blocker is unfinished", func(t *testing.T) {
		code, stdout, stderr := h.run("set", "t0002", "done")
		if code == 0 {
			t.Error("marking a blocked task done exited zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want it empty", stdout)
		}
		if !strings.Contains(stderr, "blocked by task t0001") {
			t.Errorf("stderr = %q, want it to name the blocker", stderr)
		}
		var got TaskView
		decode(t, h.mustRun("show", "t0002", "--json"), &got)
		if got.Status != "new" {
			t.Errorf("Status = %q, want the task unchanged", got.Status)
		}
	})

	t.Run("other statuses are unaffected", func(t *testing.T) {
		h.mustRun("set", "t0002", "doing")
		var got TaskView
		decode(t, h.mustRun("show", "t0002", "--json"), &got)
		if got.Status != "doing" {
			t.Errorf("Status = %q", got.Status)
		}
	})

	t.Run("finishing the blocker allows it", func(t *testing.T) {
		h.mustRun("set", "t0001", "done")
		h.mustRun("set", "t0002", "done")
		var got TaskView
		decode(t, h.mustRun("show", "t0002", "--json"), &got)
		if got.Status != "done" {
			t.Errorf("Status = %q", got.Status)
		}
	})
}

func TestSetAllowsDoneWhenBlockerIsDeclined(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "the blocker")
	h.mustRun("add", "the blocked task")
	h.mustRun("link", "add", "t0002", "blocked-by", "t0001")

	h.mustRun("set", "t0001", "declined", "--reason", "not worth doing")
	if code, _, stderr := h.run("set", "t0002", "done"); code != 0 {
		t.Errorf("a declined blocker still blocked completion: %s", stderr)
	}
}

func TestSetAllowsDoneAfterUnlinkingTheBlocker(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "the blocker")
	h.mustRun("add", "the blocked task")
	h.mustRun("link", "add", "t0002", "blocked-by", "t0001")

	h.mustRun("link", "rm", "t0002", "blocked-by", "t0001")
	if code, _, stderr := h.run("set", "t0002", "done"); code != 0 {
		t.Errorf("unlinking the blocker did not allow completion: %s", stderr)
	}
}

func TestRm(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	h.mustRun("add", "Doomed")
	h.mustRun("add", "Also doomed")
	h.mustRun("set", "t0002", "done")

	stdout := h.mustRun("rm", "t0001")
	if !strings.Contains(stdout, "Doomed") {
		t.Errorf("the removal was not reported: %q", stdout)
	}
	if _, err := os.Stat(h.taskPath("new", "t0001-doomed.md")); !os.IsNotExist(err) {
		t.Error("the task file is still there")
	}

	// Removal reaches into every status folder.
	h.mustRun("rm", "t0002")
	if _, err := os.Stat(h.taskPath("done", "t0002-also-doomed.md")); !os.IsNotExist(err) {
		t.Error("the done task is still there")
	}

	h.mustRun("add", "A survivor")
	code, stdout, stderr := h.run("rm", "t0099")
	if code == 0 {
		t.Error("removing an unknown task exited zero")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want it empty", stdout)
	}
	if !strings.Contains(stderr, "no such task") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, err := os.Stat(h.taskPath("new", "t0003-a-survivor.md")); err != nil {
		t.Error("a failed removal deleted something")
	}
}

func TestJSONOutputIsCleanOnFailure(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	for _, args := range [][]string{
		{"show", "t0099", "--json"},
		{"list", "blocked", "--json"},
		{"search", "[unclosed", "--regex", "--json"},
		{"rm", "t0099", "--json"},
	} {
		code, stdout, stderr := h.run(args...)
		if code == 0 {
			t.Errorf("backlog %v exited zero", args)
		}
		if stdout != "" {
			t.Errorf("backlog %v wrote %q to the data stream", args, stdout)
		}
		if stderr == "" {
			t.Errorf("backlog %v reported nothing on stderr", args)
		}
	}
}

func decode(t *testing.T, data string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(data), v); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, data)
	}
}

func idsOf(views []TaskView) []string {
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, num(v.ID))
	}
	return out
}

func readTaskFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMigrateAndItsWarning(t *testing.T) {
	h := newHarness(t)
	h.initBacklog()
	if err := os.Remove(h.path(".backlog", "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.taskPath("todo", "007-an-old-finding.md"),
		[]byte("---\nid: 7\ntitle: An old finding\npriority: low\ntags: []\nlinks: []\nmetadata:\n  schema: 2\n  created: 2026-08-30T20:59:51Z\n  author: agent\n  refs: []\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Every command keeps working and points at migrate.
	code, stdout, stderr := h.run("list")
	if code != 0 || !strings.Contains(stdout, "007") || !strings.Contains(stderr, "backlog migrate") {
		t.Fatalf("list on an old backlog: exit %d\n%s%s", code, stdout, stderr)
	}

	stdout = h.mustRun("migrate")
	if !strings.Contains(stdout, "007 -> t0001  An old finding") || !strings.Contains(stdout, "format version 1 -> 2") {
		t.Errorf("migrate output:\n%s", stdout)
	}
	code, stdout, stderr = h.run("show", "7")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "id       t0001\nwas      007\n") {
		t.Errorf("show by the old number after migrate: exit %d\n%s%s", code, stdout, stderr)
	}
	if out := h.mustRun("migrate"); !strings.Contains(out, "up to date") {
		t.Errorf("a second migrate: %s", out)
	}
}
