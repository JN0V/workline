package record

import (
	"os"
	"reflect"
	"testing"
)

// full is a state with every field set, so its comment shows how each is
// written.
func full() State {
	heard := 2
	return State{
		Sources:   []string{"docs/a.md", "internal/b.go"},
		Confirmed: "0123456789abcdef",
		Judged:    "fedcba9876543210",
		Comments:  3,
		Body:      "sha256:body",
		Priority:  2,
		Effort:    5,
		Title:     "fix: the title the role set",
		Split:     []int{11, 12},
		After:     map[int][]int{12: {11}},
		Kept:      []string{"#7", "#8"},
		Sections:  map[string]string{"Need": "a need", "Scope": "a scope"},
		Wrote:     map[string]string{"Need": "sha256:need"},
		Answered:  "sha256:answered",
		Revised:   []string{"Need", "Validation"},
		Dropped:   "sha256:dropped",
		Plain:     "sha256:plain",
		Deleted:   []string{"Example"},
		Proposed:  []Pending{{Act: "close-duplicate", Line: "Close it as a duplicate of #9.", Key: "k", Capped: true, Since: "2026-12-01"}},
		Done:      []Done{{Act: "rename", Was: "old", Set: "new", Level: "alone"}},
		Undone:    []Undo{{Act: "priority", Evidence: "a person set it back", Day: "2026-12-02"}},
		Did: []Did{{Act: "rename", Level: "alone", Day: "2026-12-03", At: "0123456", Model: "claude:opus",
			Body: "sha256:did", Line: "Renamed it.", Yes: "@someone"}},
		Closed:      "close-duplicate",
		Label:       "workline:proposed",
		Aside:       "sha256:aside",
		Heard:       &heard,
		HeardLast:   "IC_1",
		Revisions:   1,
		Rules:       4,
		Left:        "@someone",
		Proof:       &Proof{Kind: "flaky-n-of-n", Reason: "a race", Test: "TestRace", Runs: 20, Answers: "sha256:no-test", By: "@someone"},
		NoTest:      "sha256:no-test",
		Retest:      "key",
		Silent:      "nothing to say",
		Unread:      "sha256:unread",
		Assumed:     2,
		AssumedAt:   "2026-12-04T10:00:00Z",
		Told:        2,
		DraftsTold:  "1cf7c41e922f@2026-10-01T09:00:00Z",
		Kind:        "bug",
		Size:        "large",
		SplitTests:  true,
		AnswerHeld:  1,
		AnswerAsked: "which one?",
		AskedOn:     "sha256:asked",
		AskedLines:  []string{"sha256:l1", "sha256:l2"},
	}
}

// Given a state with every field set, When it is formatted, Then the
// comment is the one written before: what a person sees above it, and
// the record, each field in its place and style.
func TestFormatStateFull(t *testing.T) {
	s := full()
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		if v.Field(i).IsZero() {
			t.Fatalf("full() leaves %s unset: set it, and its line below", v.Type().Field(i).Name)
		}
	}
	golden(t, "testdata/state-full.golden", FormatState(s))
}

// Given a state with its commit alone, When it is formatted, Then the
// comment says only that the record is kept there.
func TestFormatStateBare(t *testing.T) {
	golden(t, "testdata/state-bare.golden", FormatState(State{Confirmed: "0123456789abcdef"}))
}

// golden compares got with the file at path; WORKLINE_GOLDEN=write
// writes it instead.
func golden(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("WORKLINE_GOLDEN") == "write" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("FormatState wrote:\n%s\nwant (%s):\n%s", got, path, want)
	}
}
