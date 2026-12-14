package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
	"github.com/weldnor/backlog/internal/taskview"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}
	t.Cleanup(task.UseSequentialIDsForTest())
	return st
}

func newTestMux(t *testing.T, st *store.Store) http.Handler {
	t.Helper()
	mux, err := newMux(st, Options{Version: "test"})
	if err != nil {
		t.Fatalf("newMux: %v", err)
	}
	return mux
}

func addTask(t *testing.T, st *store.Store, title, status, priority string, tags []string) *task.Task {
	t.Helper()
	tk := task.New(title, "", tags, nil, nil, task.AuthorAgent, priority, task.Source{}, time.Now())
	if err := st.Create(tk); err != nil {
		t.Fatalf("Create(%q): %v", title, err)
	}
	if status != task.StatusNew {
		tk.Status = status
		if status == task.StatusDeclined {
			tk.Reason = "because"
		}
		if err := st.Save(tk); err != nil {
			t.Fatalf("Save(%q): %v", title, err)
		}
	}
	return tk
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decodeBody[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response body %q: %v", w.Body.String(), err)
	}
	return v
}

func TestListTasksDefaultsToNonTerminal(t *testing.T) {
	st := newTestStore(t)
	addTask(t, st, "in progress", task.StatusDoing, task.PriorityMedium, nil)
	addTask(t, st, "waiting", task.StatusTodo, task.PriorityHigh, nil)
	addTask(t, st, "finished", task.StatusDone, task.PriorityLow, nil)
	addTask(t, st, "declined one", task.StatusDeclined, task.PriorityLow, nil)

	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodGet, "/api/tasks", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 2 {
		t.Fatalf("got %d tasks, want 2 (todo+doing only): %+v", len(got), got)
	}
	// descending priority, then ascending identifier
	if got[0].Title != "waiting" || got[1].Title != "in progress" {
		t.Errorf("order = %q, %q; want waiting (high) before in progress (medium)", got[0].Title, got[1].Title)
	}
}

func TestListTasksAllIncludesArchive(t *testing.T) {
	st := newTestStore(t)
	addTask(t, st, "waiting", task.StatusTodo, task.PriorityMedium, nil)
	addTask(t, st, "finished", task.StatusDone, task.PriorityMedium, nil)
	addTask(t, st, "declined one", task.StatusDeclined, task.PriorityMedium, nil)

	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodGet, "/api/tasks?all=1", nil)
	got := decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 3 {
		t.Fatalf("got %d tasks, want 3 with ?all=1: %+v", len(got), got)
	}
}

func TestListTasksFiltersByStatusTagPriority(t *testing.T) {
	st := newTestStore(t)
	addTask(t, st, "a", task.StatusTodo, task.PriorityHigh, []string{"bug"})
	addTask(t, st, "b", task.StatusTodo, task.PriorityLow, []string{"bug", "ux"})
	addTask(t, st, "c", task.StatusDoing, task.PriorityHigh, []string{"ux"})

	h := newTestMux(t, st)

	w := doJSON(t, h, http.MethodGet, "/api/tasks?status=todo&priority=high", nil)
	got := decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 1 || got[0].Title != "a" {
		t.Fatalf("status=todo&priority=high = %+v, want just %q", got, "a")
	}

	w = doJSON(t, h, http.MethodGet, "/api/tasks?all=1&tag=bug&tag=ux", nil)
	got = decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 1 || got[0].Title != "b" {
		t.Fatalf("tag=bug&tag=ux (AND) = %+v, want just %q", got, "b")
	}
}

func TestListTasksFiltersByAssignee(t *testing.T) {
	st := newTestStore(t)
	a := addTask(t, st, "a", task.StatusTodo, task.PriorityHigh, nil)
	addTask(t, st, "b", task.StatusTodo, task.PriorityLow, nil)
	a.Assignee = "alice"
	if err := st.Save(a); err != nil {
		t.Fatalf("Save: %v", err)
	}

	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodGet, "/api/tasks?assignee=alice", nil)
	got := decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 1 || got[0].Title != "a" {
		t.Fatalf("assignee=alice = %+v, want just %q", got, "a")
	}

	// Case-insensitive, matching the tag and priority filters.
	w = doJSON(t, h, http.MethodGet, "/api/tasks?assignee=ALICE", nil)
	got = decodeBody[[]taskview.TaskView](t, w)
	if len(got) != 1 || got[0].Title != "a" {
		t.Fatalf("assignee=ALICE = %+v, want just %q", got, "a")
	}
}

func TestListTasksRejectsUnknownFilter(t *testing.T) {
	h := newTestMux(t, newTestStore(t))
	w := doJSON(t, h, http.MethodGet, "/api/tasks?status=bogus", nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	var env errorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Error == "" {
		t.Fatalf("body = %q, want a JSON error envelope", w.Body.String())
	}
}

func TestRepoInfoCountsOldLayoutFiles(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "in its folder", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	if got := decodeBody[repoInfo](t, doJSON(t, h, http.MethodGet, "/api/repo", nil)); got.LegacyFiles != 0 {
		t.Errorf("legacy_files = %d on a backlog in the current layout, want 0", got.LegacyFiles)
	}

	if err := os.Rename(tk.Path, filepath.Join(st.TasksPath(), filepath.Base(tk.Path))); err != nil {
		t.Fatal(err)
	}
	if got := decodeBody[repoInfo](t, doJSON(t, h, http.MethodGet, "/api/repo", nil)); got.LegacyFiles != 1 {
		t.Errorf("legacy_files = %d with one old-layout file, want 1", got.LegacyFiles)
	}
}

func TestRepoInfoCountsSequentialNumbers(t *testing.T) {
	st := newTestStore(t)
	addTask(t, st, "random", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)
	if got := decodeBody[repoInfo](t, doJSON(t, h, http.MethodGet, "/api/repo", nil)); got.LegacyIDs != 0 {
		t.Errorf("legacy_ids = %d, want 0", got.LegacyIDs)
	}
	old := "---\nid: 7\ntitle: Old\npriority: low\ntags: []\nlinks: []\n---\n"
	if err := os.WriteFile(filepath.Join(st.StatusPath(task.StatusTodo), "007-old.md"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := decodeBody[repoInfo](t, doJSON(t, h, http.MethodGet, "/api/repo", nil)); got.LegacyIDs != 1 {
		t.Errorf("legacy_ids = %d with one numbered task, want 1", got.LegacyIDs)
	}
	// An old number still reaches the task through the API.
	if w := doJSON(t, h, http.MethodGet, "/api/tasks/007", nil); w.Code != http.StatusOK {
		t.Errorf("GET /api/tasks/007 = %d", w.Code)
	}
}

func TestGetTaskNotFound(t *testing.T) {
	h := newTestMux(t, newTestStore(t))
	w := doJSON(t, h, http.MethodGet, "/api/tasks/42", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404, body %s", w.Code, w.Body.String())
	}
}

func TestGetTaskFound(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "findable", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodGet, "/api/tasks/"+itoa(tk.ID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Title != "findable" {
		t.Errorf("title = %q, want %q", got.Title, "findable")
	}
}

func TestCreateTaskMinimal(t *testing.T) {
	st := newTestStore(t)
	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodPost, "/api/tasks", createRequest{Title: "captured from the UI"})
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Status != task.StatusNew || got.Priority != task.DefaultPriority || got.Metadata.Author != task.AuthorHuman {
		t.Errorf("created task = %+v, want status new, priority %s, author %s", got, task.DefaultPriority, task.AuthorHuman)
	}

	onDisk, err := st.Find(got.ID)
	if err != nil {
		t.Fatalf("task not on disk: %v", err)
	}
	if onDisk.Title != "captured from the UI" {
		t.Errorf("on-disk title = %q", onDisk.Title)
	}
}

func TestCreateTaskFullContext(t *testing.T) {
	st := newTestStore(t)
	h := newTestMux(t, st)
	req := createRequest{
		Title: "full", Description: "body text", Tags: []string{"a", "b"},
		Priority: task.PriorityHigh, Files: []string{"main.go"}, Refs: []string{"issue:1"},
	}
	w := doJSON(t, h, http.MethodPost, "/api/tasks", req)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Priority != task.PriorityHigh || got.Description != "body text" ||
		len(got.Tags) != 2 || len(got.Metadata.Source.Files) != 1 || len(got.Metadata.Refs) != 1 {
		t.Errorf("created task = %+v, missing supplied fields", got)
	}
}

func TestCreateTaskWithAssignee(t *testing.T) {
	st := newTestStore(t)
	h := newTestMux(t, st)
	req := createRequest{Title: "captured", Assignee: "  alice  "}
	w := doJSON(t, h, http.MethodPost, "/api/tasks", req)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Assignee != "alice" {
		t.Errorf("Assignee = %q, want trimmed \"alice\"", got.Assignee)
	}
}

func TestCreateTaskWithLinks(t *testing.T) {
	st := newTestStore(t)
	target := addTask(t, st, "target", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)
	req := createRequest{Title: "source", Links: []linkJSON{{Type: task.LinkBlocks, ID: jsonID(target.ID)}}}
	w := doJSON(t, h, http.MethodPost, "/api/tasks", req)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if len(got.Links) != 1 || got.Links[0].Type != task.LinkBlocks || got.Links[0].ID != target.ID {
		t.Errorf("Links = %+v, want [{%s %v}]", got.Links, task.LinkBlocks, target.ID)
	}
}

func TestCreateTaskRejectsUnknownLinkType(t *testing.T) {
	st := newTestStore(t)
	target := addTask(t, st, "target", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)
	req := createRequest{Title: "source", Links: []linkJSON{{Type: "blockd-by", ID: jsonID(target.ID)}}}
	w := doJSON(t, h, http.MethodPost, "/api/tasks", req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestCreateTaskRejectsEmptyTitle(t *testing.T) {
	st := newTestStore(t)
	h := newTestMux(t, st)
	w := doJSON(t, h, http.MethodPost, "/api/tasks", createRequest{Title: "   "})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	tasks, _ := st.Tasks()
	if len(tasks) != 0 {
		t.Errorf("a task was created despite the empty title: %+v", tasks)
	}
}

func TestCreateTaskRejectsInvalidPriority(t *testing.T) {
	h := newTestMux(t, newTestStore(t))
	w := doJSON(t, h, http.MethodPost, "/api/tasks", createRequest{Title: "x", Priority: "urgent"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestCreateTaskConcurrentGetsDistinctIDs(t *testing.T) {
	st := newTestStore(t)
	h := newTestMux(t, st)

	const n = 12
	var wg sync.WaitGroup
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := doJSON(t, h, http.MethodPost, "/api/tasks", createRequest{Title: "concurrent"})
			if w.Code != http.StatusCreated {
				t.Errorf("create %d: status = %d, body %s", i, w.Code, w.Body.String())
				return
			}
			ids[i] = decodeBody[taskview.TaskView](t, w).ID
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if seen[id] {
			t.Fatalf("identifier %s claimed by more than one concurrent create: %v", id, ids)
		}
		seen[id] = true
	}
	if len(seen) != n {
		t.Fatalf("got %d distinct identifiers, want %d: %v", len(seen), n, ids)
	}
}

func TestPatchDescriptionOnlyLeavesOtherFieldsUnchanged(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "keep me", task.StatusDoing, task.PriorityHigh, []string{"bug"})
	h := newTestMux(t, st)

	desc := "a new description"
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Description: &desc})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Title != "keep me" || got.Status != task.StatusDoing || got.Priority != task.PriorityHigh ||
		len(got.Tags) != 1 || got.Tags[0] != "bug" || got.Description != desc {
		t.Errorf("patched task = %+v, only description should have changed", got)
	}
}

func TestPatchSetsAndClearsAssignee(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "keep me", task.StatusDoing, task.PriorityHigh, nil)
	h := newTestMux(t, st)

	assignee := "alice"
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Assignee: &assignee})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Assignee != "alice" {
		t.Fatalf("Assignee = %q, want alice", got.Assignee)
	}

	empty := ""
	w2 := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Assignee: &empty})
	got2 := decodeBody[taskview.TaskView](t, w2)
	if got2.Assignee != "" {
		t.Fatalf("Assignee = %q, want cleared", got2.Assignee)
	}
}

func TestPatchSetsAndReplacesLinks(t *testing.T) {
	st := newTestStore(t)
	target := addTask(t, st, "target", task.StatusTodo, task.PriorityMedium, nil)
	tk := addTask(t, st, "source", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	links := []linkJSON{{Type: task.LinkBlocks, ID: jsonID(target.ID)}}
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Links: &links})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if len(got.Links) != 1 || got.Links[0].Type != task.LinkBlocks {
		t.Fatalf("Links = %+v, want [{%s %v}]", got.Links, task.LinkBlocks, target.ID)
	}

	// A second PATCH replaces the list rather than appending to it — the same
	// full-replacement semantics tags use.
	replacement := []linkJSON{{Type: task.LinkRelated, ID: jsonID(target.ID)}}
	w2 := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Links: &replacement})
	got2 := decodeBody[taskview.TaskView](t, w2)
	if len(got2.Links) != 1 || got2.Links[0].Type != task.LinkRelated {
		t.Fatalf("Links = %+v, want the list replaced with [{related %v}]", got2.Links, target.ID)
	}
}

func TestPatchRejectsDoneWhileBlocked(t *testing.T) {
	st := newTestStore(t)
	blocker := addTask(t, st, "the blocker", task.StatusTodo, task.PriorityMedium, nil)
	tk := addTask(t, st, "the blocked task", task.StatusTodo, task.PriorityMedium, nil)
	tk.Links = []task.Link{{Type: task.LinkBlockedBy, ID: blocker.ID}}
	if err := st.Save(tk); err != nil {
		t.Fatalf("Save: %v", err)
	}
	h := newTestMux(t, st)

	status := task.StatusDone
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status})
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 while blocked, body %s", w.Code, w.Body.String())
	}
	onDisk, _ := st.Find(tk.ID)
	if onDisk.Status != task.StatusTodo {
		t.Errorf("task status changed to %q despite the rejected request", onDisk.Status)
	}

	t.Run("declining the blocker clears it", func(t *testing.T) {
		blockerStatus, reason := task.StatusDeclined, "not worth it"
		if w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(blocker.ID), patchRequest{Status: &blockerStatus, Reason: &reason}); w.Code != http.StatusOK {
			t.Fatalf("declining the blocker: status = %d, body %s", w.Code, w.Body.String())
		}
		w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status})
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 once the blocker is declined, body %s", w.Code, w.Body.String())
		}
	})
}

func TestPatchAllowsDoneWhileUnlinkingTheBlockerInTheSameRequest(t *testing.T) {
	st := newTestStore(t)
	blocker := addTask(t, st, "the blocker", task.StatusTodo, task.PriorityMedium, nil)
	tk := addTask(t, st, "the blocked task", task.StatusTodo, task.PriorityMedium, nil)
	tk.Links = []task.Link{{Type: task.LinkBlockedBy, ID: blocker.ID}}
	if err := st.Save(tk); err != nil {
		t.Fatalf("Save: %v", err)
	}
	h := newTestMux(t, st)

	status := task.StatusDone
	noLinks := []linkJSON{}
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status, Links: &noLinks})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 when the blocking link is cleared in the same request, body %s", w.Code, w.Body.String())
	}
}

func TestPatchRejectsSelfLink(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "source", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	links := []linkJSON{{Type: task.LinkRelated, ID: jsonID(tk.ID)}}
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Links: &links})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 self-linking, body %s", w.Code, w.Body.String())
	}
}

func TestPatchDeclineRequiresReason(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "will decline", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	status := task.StatusDeclined
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 declining without a reason, body %s", w.Code, w.Body.String())
	}
	onDisk, _ := st.Find(tk.ID)
	if onDisk.Status != task.StatusTodo {
		t.Errorf("task status changed to %q despite the rejected request", onDisk.Status)
	}
}

func TestPatchDeclineWithReasonMovesToArchive(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "will decline", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	status, reason := task.StatusDeclined, "not worth it"
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status, Reason: &reason})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Status != task.StatusDeclined || got.Reason != reason {
		t.Errorf("patched task = %+v, want declined with the given reason", got)
	}
}

func TestPatchReopenClearsReason(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "was declined", task.StatusDeclined, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	status, reason := task.StatusTodo, ""
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Status: &status, Reason: &reason})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.Status != task.StatusTodo || got.Reason != "" {
		t.Errorf("patched task = %+v, want todo with the reason cleared", got)
	}
}

func TestPatchReasonOnNonDeclinedIsRejected(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "still open", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	reason := "why though"
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Reason: &reason})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a reason on a non-declined task, body %s", w.Code, w.Body.String())
	}
}

func TestPatchRejectsEmptyTitle(t *testing.T) {
	st := newTestStore(t)
	tk := addTask(t, st, "keep this title", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	empty := "   "
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/"+itoa(tk.ID), patchRequest{Title: &empty})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	onDisk, _ := st.Find(tk.ID)
	if onDisk.Title != "keep this title" {
		t.Errorf("title changed to %q despite the rejected request", onDisk.Title)
	}
}

func TestPatchUnknownTaskNotFound(t *testing.T) {
	h := newTestMux(t, newTestStore(t))
	title := "x"
	w := doJSON(t, h, http.MethodPatch, "/api/tasks/999", patchRequest{Title: &title})
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestDeleteTaskRemovesFileAndReportsIt(t *testing.T) {
	st := newTestStore(t)
	keep := addTask(t, st, "keep me", task.StatusTodo, task.PriorityMedium, nil)
	drop := addTask(t, st, "delete me", task.StatusTodo, task.PriorityHigh, nil)
	h := newTestMux(t, st)

	w := doJSON(t, h, http.MethodDelete, "/api/tasks/"+itoa(drop.ID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body.String())
	}
	got := decodeBody[taskview.TaskView](t, w)
	if got.ID != drop.ID || got.Title != "delete me" {
		t.Errorf("response = %+v, want the removed task %v", got, drop.ID)
	}

	if _, err := st.Find(drop.ID); err == nil {
		t.Errorf("task %v still in the store after delete", drop.ID)
	}
	if _, err := st.Find(keep.ID); err != nil {
		t.Errorf("unrelated task %v disappeared: %v", keep.ID, err)
	}

	list := doJSON(t, h, http.MethodGet, "/api/tasks?all=1", nil)
	for _, v := range decodeBody[[]taskview.TaskView](t, list) {
		if v.ID == drop.ID {
			t.Errorf("GET /api/tasks still lists the deleted task %v", drop.ID)
		}
	}
}

func TestDeleteUnknownTaskNotFound(t *testing.T) {
	st := newTestStore(t)
	keep := addTask(t, st, "keep me", task.StatusTodo, task.PriorityMedium, nil)
	h := newTestMux(t, st)

	w := doJSON(t, h, http.MethodDelete, "/api/tasks/999", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404, body %s", w.Code, w.Body.String())
	}
	var env errorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Error == "" {
		t.Fatalf("body = %q, want a non-empty JSON error envelope", w.Body.String())
	}
	if _, err := st.Find(keep.ID); err != nil {
		t.Errorf("task %v was removed by a delete of an unknown id: %v", keep.ID, err)
	}
}

func TestErrorEnvelopeStatusCodes(t *testing.T) {
	h := newTestMux(t, newTestStore(t))

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		want   int
	}{
		{"validation", http.MethodPost, "/api/tasks", createRequest{Priority: "bogus"}, http.StatusBadRequest},
		{"not found", http.MethodGet, "/api/tasks/12345", nil, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := doJSON(t, h, c.method, c.path, c.body)
			if w.Code != c.want {
				t.Fatalf("status = %d, want %d, body %s", w.Code, c.want, w.Body.String())
			}
			var env errorEnvelope
			if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Error == "" {
				t.Fatalf("body = %q, want a non-empty JSON error envelope", w.Body.String())
			}
		})
	}
}

func itoa(id string) string { return id }
