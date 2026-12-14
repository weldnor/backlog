package task

import (
	"strings"
	"testing"
	"time"
)

func TestNewIDHasTheDocumentedShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		id := NewID()
		got, ok := NormalizeID(id)
		if !ok || got != id {
			t.Fatalf("NewID() = %q, which does not normalize to itself", id)
		}
		if len(id) != IDLength || IsLegacyID(id) || !strings.ContainsRune(idLetters, rune(id[0])) {
			t.Fatalf("NewID() = %q: want %d characters starting with a letter", id, IDLength)
		}
		seen[id] = true
	}
	// 2000 draws from ~23 million: a repeat here means the source is broken,
	// not unlucky.
	if len(seen) < 1990 {
		t.Errorf("only %d distinct identifiers in 2000 draws", len(seen))
	}
}

func TestNormalizeID(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"k7f3a", "k7f3a", true},
		{" K7F3A ", "k7f3a", true},
		{"7", "7", true},
		{"007", "7", true},
		{"1234", "1234", true},
		{"0", "", false},
		{"", "", false},
		{"k7f3", "", false},   // too short
		{"k7f3ab", "", false}, // too long
		{"17f3a", "", false},  // starts with a digit but is not a number
		{"k7f3i", "", false},  // i is not in the alphabet
		{"k7-3a", "", false},
		{"-7", "", false},
	}
	for _, c := range cases {
		got, ok := NormalizeID(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("NormalizeID(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestCompareIDsPutsLegacyNumbersFirstInNumericOrder(t *testing.T) {
	ids := []string{"b0000", "10", "a9999", "9", "100"}
	want := []string{"9", "10", "100", "a9999", "b0000"}
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if CompareIDs(ids[j], ids[i]) < 0 {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", ids, want)
	}
}

func TestListingOrderIsOldestFirst(t *testing.T) {
	at := func(id, created string) *Task { return &Task{ID: id, Meta: Metadata{Created: created}} }
	tasks := []*Task{
		at("aaaaa", "2026-12-02T00:00:00Z"),
		at("zzzzz", "2026-12-01T00:00:00Z"),
		at("bbbbb", "2026-12-02T00:00:00Z"), // same second as aaaaa: id breaks the tie
		at("ccccc", "not a time"),           // unreadable: last
	}
	SortByCreated(tasks)
	var got []string
	for _, tk := range tasks {
		got = append(got, tk.ID)
	}
	if want := "zzzzz,aaaaa,bbbbb,ccccc"; strings.Join(got, ",") != want {
		t.Errorf("order = %s, want %s", strings.Join(got, ","), want)
	}
}

func TestLegacyIDRoundTrips(t *testing.T) {
	tk := New("Migrated", "", nil, nil, nil, AuthorAgent, DefaultPriority, Source{}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	tk.ID = "k7f3a"
	tk.Meta.LegacyID = "7"
	data := tk.Bytes()
	if !strings.Contains(string(data), "\n  legacy-id: 7\n") {
		t.Fatalf("legacy-id is not written:\n%s", data)
	}
	back, err := Parse("k7f3a-migrated.md", StatusNew, data)
	if err != nil {
		t.Fatal(err)
	}
	if back.ID != "k7f3a" || back.Meta.LegacyID != "7" || len(back.Issues) != 0 {
		t.Errorf("read back id %q legacy-id %q issues %v", back.ID, back.Meta.LegacyID, back.Issues)
	}
}
