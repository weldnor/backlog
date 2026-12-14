package tokens

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/weldnor/backlog/internal/task"
)

// fixture mirrors one case of testdata/tokens.json. Pointers tell an absent
// field from an empty one, as the TypeScript side's toEqual does.
type fixture struct {
	Name  string `json:"name"`
	Input string `json:"input"`
	Want  struct {
		Title    string   `json:"title"`
		Priority *string  `json:"priority"`
		Tags     []string `json:"tags"`
		Assignee *string  `json:"assignee"`
		Status   *string  `json:"status"`
	} `json:"want"`
}

func loadFixtures(t *testing.T) []fixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Capture []fixture `json:"capture"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Capture) == 0 {
		t.Fatal("no capture fixtures")
	}
	return file.Capture
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestParseDraftFixtures(t *testing.T) {
	for _, f := range loadFixtures(t) {
		t.Run(f.Name, func(t *testing.T) {
			got := ParseDraft(f.Input)
			want := Draft{
				Title:    f.Want.Title,
				Priority: deref(f.Want.Priority),
				Tags:     f.Want.Tags,
				Assignee: deref(f.Want.Assignee),
				Status:   deref(f.Want.Status),
			}
			if want.Tags == nil {
				want.Tags = []string{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ParseDraft(%q)\n got %+v\nwant %+v", f.Input, got, want)
			}
		})
	}
}

func TestParseQuery(t *testing.T) {
	cases := []struct {
		in   string
		want Query
	}{
		{"", Query{}},
		{">open", Query{Statuses: []string{"new", "todo", "doing"}}},
		{">declined", Query{Statuses: []string{"declined"}}},
		{">open >todo >done", Query{Statuses: []string{"new", "todo", "doing", "done"}}},
		{"!high !low !high", Query{Priorities: []string{"high", "low"}}},
		{"#a #B #b", Query{Tags: []string{"a", "B"}}},
		{"@Ann", Query{Assignee: "Ann"}},
		{"fix  >later the !urgent parser", Query{Text: "fix >later the !urgent parser"}},
		{">open #webui !high origin", Query{
			Statuses:   []string{"new", "todo", "doing"},
			Tags:       []string{"webui"},
			Priorities: []string{"high"},
			Text:       "origin",
		}},
	}
	for _, c := range cases {
		if got := ParseQuery(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseQuery(%q)\n got %+v\nwant %+v", c.in, got, c.want)
		}
	}
}

func mk(id int, status, priority, assignee, title, body string, tags ...string) *task.Task {
	return &task.Task{ID: strconv.Itoa(id), Status: status, Priority: priority, Assignee: assignee, Title: title, Body: body, Tags: tags}
}

func ids(tasks []*task.Task) []int {
	out := []int{}
	for _, t := range tasks {
		n, _ := strconv.Atoi(t.ID)
		out = append(out, n)
	}
	return out
}

func TestFilter(t *testing.T) {
	all := []*task.Task{
		mk(1, "new", "high", "", "CORS origin check", "", "webui"),
		mk(2, "todo", "high", "ann", "Other thing", "the Origin header is trusted", "webui", "security"),
		mk(3, "doing", "low", "", "origin again", "", "webui"),
		mk(4, "done", "high", "", "origin fixed", "", "webui"),
		mk(5, "declined", "high", "", "origin wontfix", "", "webui"),
		mk(6, "todo", "high", "", "unrelated", "", "WebUI"),
		mk(7, "todo", "medium", "Ann", "tagged only", "", "origin"),
	}
	cases := []struct {
		query string
		want  []int
	}{
		{"", []int{1, 2, 3, 4, 5, 6, 7}},
		// The spec's combined query: open, tagged webui, high, mentions origin.
		{">open #webui !high origin", []int{1, 2}},
		{">open", []int{1, 2, 3, 6, 7}},
		{">declined", []int{5}},
		{"!high !low", []int{1, 2, 3, 4, 5, 6}},
		{"#webui #security", []int{2}},
		{"#WEBUI", []int{1, 2, 3, 4, 5, 6}},
		{"@ann", []int{2, 7}},
		// Free text matches tags too, as `backlog search` does.
		{"origin", []int{1, 2, 3, 4, 5, 7}},
		{"ORIGIN HEADER", []int{2}},
	}
	for _, c := range cases {
		q := ParseQuery(c.query)
		if got := ids(q.Filter(all)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Filter(%q) = %v, want %v", c.query, got, c.want)
		}
		if q.Empty() != (c.query == "") {
			t.Errorf("Empty(%q) = %v", c.query, q.Empty())
		}
	}
	if !ParseQuery("#security").Match(all[1]) || ParseQuery("#security").Match(all[0]) {
		t.Error("Match disagrees with Filter")
	}
}
