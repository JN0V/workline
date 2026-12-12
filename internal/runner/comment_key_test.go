package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/forge"
)

// A new comment only for {body, issue} (review of #2352, round 3):
// Given a comment intention on an issue,
// When it is {body, issue}, Then one new comment is posted;
// When it carries more and no sticky key, Then it fails, "a sticky comment
// needs a key", and nothing is posted: a role that forgets its key does not
// post a new comment each run.
func TestOnlyBodyAndIssueIsANewComment(t *testing.T) {
	data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 1, Title: "Keep the last row", Author: "ann", Insider: true}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	a := &applier{forge: f, role: "product-owner"}
	if err := a.apply(intent.Intention{Kind: "comment", Value: map[string]any{"issue": 1, "body": "a question"}}); err != nil {
		t.Fatalf("{body, issue}: %v", err)
	}
	if err := a.apply(intent.Intention{Kind: "comment", Value: map[string]any{"issue": 1, "body": "a state", "update-only": true}}); err == nil || !strings.Contains(err.Error(), "a sticky comment needs a key") {
		t.Errorf("a comment with more than {body, issue} and no key: %v, want the key asked", err)
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, n := range notes {
		bodies = append(bodies, n.Body)
	}
	if len(notes) != 1 || !strings.Contains(notes[0].Body, "a question") {
		t.Errorf("the issue holds %d comments, want the question alone: %q", len(notes), bodies)
	}
}
