package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/weldnor/backlog/internal/migrate"
	"github.com/weldnor/backlog/internal/ops"
	"github.com/weldnor/backlog/internal/store"
	"github.com/weldnor/backlog/internal/task"
	"github.com/weldnor/backlog/internal/taskview"
)

// hookDiag returns the writer hook diagnostics go to: opts.Log if the caller
// gave one, discarded otherwise. A hook's own success or failure is not
// something an HTTP client can be handed inline, so it goes wherever the web UI's
// other best-effort diagnostics go.
func hookDiag(opts Options) io.Writer {
	if opts.Log == nil {
		return io.Discard
	}
	return opts.Log.Writer()
}

// deref reads a patchRequest string pointer, treating "not supplied" the same
// as "supplied empty".
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// linkJSON is the JSON shape a create or patch request uses for one link,
// mirroring taskview.LinkView.
type linkJSON struct {
	Type string `json:"type"`
	ID   jsonID `json:"id"`
}

// jsonID is a task identifier in a request body. It is a string, as the API
// reports it, but a bare number is still taken so that a client written when
// identifiers were sequential integers keeps working against a backlog that
// has not been migrated.
type jsonID string

func (j *jsonID) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*j = jsonID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("a task identifier must be a string")
	}
	*j = jsonID(n.String())
	return nil
}

// fromJSONLinks converts request-supplied links to the internal model as
// given; ops validates and normalises them with every other rule.
func fromJSONLinks(raw []linkJSON) []task.Link {
	out := make([]task.Link, 0, len(raw))
	for _, l := range raw {
		out = append(out, task.Link{Type: l.Type, ID: string(l.ID)})
	}
	return out
}

// newMux builds the server's routes: the JSON API under /api and the
// embedded web UI everywhere else.
func newMux(st *store.Store, opts Options) (*http.ServeMux, error) {
	assets, err := webAssets()
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/repo", handleRepoInfo(st, opts))
	mux.HandleFunc("GET /api/tasks", handleListTasks(st))
	mux.HandleFunc("POST /api/tasks", handleCreateTask(st, opts))
	mux.HandleFunc("GET /api/tasks/{id}", handleGetTask(st))
	mux.HandleFunc("PATCH /api/tasks/{id}", handlePatchTask(st, opts))
	mux.HandleFunc("DELETE /api/tasks/{id}", handleDeleteTask(st, opts))
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return mux, nil
}

// repoInfo is the JSON shape of GET /api/repo: just enough for the UI's top
// bar chip (project name, git branch) and version string, none of which is
// per-task, plus how many task files are still in the old flat layout and how
// many tasks still carry a sequential number, so the UI can warn about them.
type repoInfo struct {
	Name        string `json:"name"`
	Branch      string `json:"branch"`
	Version     string `json:"version"`
	LegacyFiles int    `json:"legacy_files"`
	// LegacyIDs counts tasks that `backlog migrate` would give a random
	// identifier.
	LegacyIDs int `json:"legacy_ids"`
}

func handleRepoInfo(st *store.Store, opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		legacy, _ := st.LegacyFiles()
		_, legacyIDs, _ := migrate.Status(st)
		writeJSON(w, repoInfo{
			Name:        filepath.Base(st.Project),
			Branch:      store.Provenance(st.Project).Branch,
			Version:     opts.Version,
			LegacyFiles: len(legacy),
			LegacyIDs:   legacyIDs,
		})
	}
}

func handleListTasks(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tasks, err := selectTasks(st, r.URL.Query())
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		task.SortByPriorityThenCreated(tasks)
		writeJSON(w, taskview.Views(tasks))
	}
}

func handleGetTask(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		t, err := st.Find(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, taskview.View(t))
	}
}

// handleDeleteTask removes a task's file exactly as `backlog rm` does, reusing
// ops.Remove, and reports the removed task's view. An unknown id surfaces as
// the same 404 handleGetTask returns.
func handleDeleteTask(st *store.Store, opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		t, err := ops.Remove(st, hookDiag(opts), id)
		if err != nil {
			writeOpsError(w, err)
			return
		}
		writeJSON(w, taskview.View(t))
	}
}

// createRequest is the JSON body POST /api/tasks accepts, mirroring the
// fields `backlog add` accepts.
type createRequest struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Tags        []string   `json:"tags"`
	Priority    string     `json:"priority"`
	Assignee    string     `json:"assignee"`
	Files       []string   `json:"files"`
	Refs        []string   `json:"refs"`
	Links       []linkJSON `json:"links"`
}

func handleCreateTask(st *store.Store, opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "request body must be JSON: "+err.Error())
			return
		}

		// Everything created through the UI is a human sitting at a browser,
		// never an agent — see design.md's "Task creation always records
		// author: human".
		t, err := ops.Add(st, hookDiag(opts), ops.AddRequest{
			Title:       req.Title,
			Description: req.Description,
			Tags:        req.Tags,
			Files:       req.Files,
			Refs:        req.Refs,
			Links:       fromJSONLinks(req.Links),
			Author:      task.AuthorHuman,
			Priority:    req.Priority,
			Assignee:    req.Assignee,
		})
		if err != nil {
			writeOpsError(w, err)
			return
		}
		writeJSONStatus(w, http.StatusCreated, taskview.View(t))
	}
}

// patchRequest is the JSON body PATCH /api/tasks/{id} accepts. Every field is
// a pointer so the handler can tell "not supplied" (nil) apart from
// "supplied as the zero value" (a non-nil pointer to "" or an empty slice).
type patchRequest struct {
	Title       *string     `json:"title"`
	Description *string     `json:"description"`
	Tags        *[]string   `json:"tags"`
	Priority    *string     `json:"priority"`
	Status      *string     `json:"status"`
	Reason      *string     `json:"reason"`
	Assignee    *string     `json:"assignee"`
	Refs        *[]string   `json:"refs"`
	Links       *[]linkJSON `json:"links"`
}

func handlePatchTask(st *store.Store, opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		var req patchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "request body must be JSON: "+err.Error())
			return
		}
		// A status or priority sent as an empty string is not "unchanged",
		// it is an unknown value, as it always has been.
		if req.Status != nil && *req.Status == "" {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown status %q, expected one of %s", "", strings.Join(task.Statuses, ", ")))
			return
		}
		if req.Priority != nil && *req.Priority == "" {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown priority %q, expected one of %s", "", strings.Join(task.Priorities, ", ")))
			return
		}

		// A PATCH can carry workflow fields (status, priority, reason, refs),
		// content fields (title, description, tags, links) and the assignee
		// in one request; ops applies them in one write and fires whichever
		// of the CLI's hooks match - the same events `set`, `edit` and
		// `assign` fire, just possibly several at once here.
		var change ops.Change
		if req.Status != nil || req.Priority != nil || req.Reason != nil || req.Refs != nil {
			change.Set = &ops.SetChange{
				Status:      deref(req.Status),
				Priority:    deref(req.Priority),
				Reason:      req.Reason,
				ReplaceRefs: req.Refs,
			}
		}
		if req.Title != nil || req.Description != nil || req.Tags != nil || req.Links != nil {
			change.Edit = &ops.EditChange{Title: req.Title, Description: req.Description, Tags: req.Tags}
			if req.Links != nil {
				links := fromJSONLinks(*req.Links)
				change.Edit.Links = &links
			}
		}
		if req.Assignee != nil {
			change.Assign = &ops.AssignChange{Assignee: *req.Assignee}
		}

		t, err := ops.Update(st, hookDiag(opts), id, change)
		if err != nil {
			writeOpsError(w, err)
			return
		}
		writeJSON(w, taskview.View(t))
	}
}

// writeOpsError maps an error from internal/ops to the status the API has
// always answered it with.
func writeOpsError(w http.ResponseWriter, err error) {
	var inv *ops.InvalidError
	switch {
	case errors.Is(err, ops.ErrNoSuchTask):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &inv):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ops.ErrBlockedDone), errors.Is(err, ops.ErrHookRefused):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// selectTasks reads a backlog and returns the tasks matching q's status, tag
// and priority filters, using the same selection rules `backlog list --all`
// applies: an explicit ?status is taken at face value; otherwise new, todo
// and doing — the non-terminal statuses — are in scope, with done and
// declined added by ?all=1. Multiple ?tag values must all match; multiple
// ?priority values match if any do.
func selectTasks(st *store.Store, q url.Values) ([]*task.Task, error) {
	statuses, err := selectedStatuses(q)
	if err != nil {
		return nil, err
	}
	priorities, err := selectedPriorities(q)
	if err != nil {
		return nil, err
	}
	tags := q["tag"]
	assignee := strings.TrimSpace(q.Get("assignee"))

	all, err := st.Tasks()
	if err != nil {
		return nil, err
	}
	var out []*task.Task
	for _, t := range all {
		if !statuses[t.Status] {
			continue
		}
		if priorities != nil && !priorities[t.Priority] {
			continue
		}
		if !hasAllTags(t, tags) {
			continue
		}
		if assignee != "" && !strings.EqualFold(t.Assignee, assignee) {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func selectedStatuses(q url.Values) (map[string]bool, error) {
	out := map[string]bool{}
	if statuses := q["status"]; len(statuses) > 0 {
		for _, v := range statuses {
			v = strings.ToLower(strings.TrimSpace(v))
			if !task.ValidStatus(v) {
				return nil, fmt.Errorf("unknown status %q, expected one of %s", v, strings.Join(task.Statuses, ", "))
			}
			out[v] = true
		}
		return out, nil
	}
	out[task.StatusNew] = true
	out[task.StatusTodo] = true
	out[task.StatusDoing] = true
	if isTrue(q.Get("all")) {
		out[task.StatusDone] = true
		out[task.StatusDeclined] = true
	}
	return out, nil
}

func selectedPriorities(q url.Values) (map[string]bool, error) {
	priorities := q["priority"]
	if len(priorities) == 0 {
		return nil, nil
	}
	out := map[string]bool{}
	for _, v := range priorities {
		v = strings.ToLower(strings.TrimSpace(v))
		if !task.ValidPriority(v) {
			return nil, fmt.Errorf("unknown priority %q, expected one of %s", v, strings.Join(task.Priorities, ", "))
		}
		out[v] = true
	}
	return out, nil
}

func isTrue(v string) bool { return v == "1" || v == "true" }

func hasAllTags(t *task.Task, tags []string) bool {
	for _, tag := range tags {
		if !t.HasTag(tag) {
			return false
		}
	}
	return true
}

func pathID(r *http.Request) (string, error) {
	raw := r.PathValue("id")
	id, ok := task.NormalizeID(strings.TrimLeft(raw, "#"))
	if !ok {
		return "", fmt.Errorf("%q is not a task identifier", raw)
	}
	return id, nil
}
