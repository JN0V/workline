package tester

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/intent"
)

// guardIDs are the two tests of the project already there that guard the
// scenario kept as today.
var guardIDs = []string{"app.test_old", "app.test_add"}

// noneAnswer is a tester answer that writes no test, declares two guards
// of a scenario kept as today, and names `proof: none`.
func noneAnswer() []intent.Intention {
	return []intent.Intention{
		{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "reason": "a person reads it"}},
		{Kind: "covers", Value: map[string]any{"scenario": "Addition kept", "tests": []any{guardIDs[0], guardIDs[1]},
			"guard": true, "reason": "kept as today: guarded by the tests already there"}},
		{Kind: "note", Value: "proof: none — the guards of the kept scenario are in the project already."},
	}
}

// issueComment is the body of the issue comment a run wrote, and the
// body of its Draft when it opened one.
func issueComment(t *testing.T, runDir string) (comment, draft string, opened bool) {
	t.Helper()
	intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range intents {
		if m, ok := in.Value.(map[string]any); ok && in.Kind == "comment" {
			comment, _ = m["body"].(string)
		}
	}
	if comment == "" {
		t.Fatalf("the run wrote no issue comment: %+v", intents)
	}
	raw, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml"))
	if err != nil {
		return comment, "", false
	}
	var mr map[string]any
	if err := yaml.Unmarshal(raw, &mr); err != nil {
		t.Fatal(err)
	}
	draft, _ = mr["body"].(string)
	return comment, draft, true
}

// Guards frozen, said: given a tester answer whose tests are all guards
// (two tests already there, a scenario kept as today), when its Draft
// opens, then the issue comment names the frozen tests and says the
// developer builds against them.
func TestGuardsFrozenAreNamedInTheIssueComment(t *testing.T) {
	code, runDir := guardPost(t, noneAnswer())
	if code != 0 {
		said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
		t.Fatalf("Post = %d, want 0; its verdict:\n%s", code, said)
	}
	comment, _, _ := issueComment(t, runDir)
	for _, id := range guardIDs {
		if !strings.Contains(comment, id) {
			t.Errorf("the issue comment does not name the frozen guard %q:\n%s", id, comment)
		}
	}
	if !strings.Contains(strings.ToLower(comment), "builds against") {
		t.Errorf("the issue comment does not say the developer builds against them:\n%s", comment)
	}
	if strings.Contains(strings.ToLower(comment), "no frozen test") {
		t.Errorf("the issue comment says no frozen test, the guards are frozen:\n%s", comment)
	}
}

// Truly none: given `proof: none` with no test, when the comment is
// written, then it says no frozen test, as today.
func TestProofNoneWithNoTestSaysNoFrozenTest(t *testing.T) {
	code, runDir := guardPost(t, []intent.Intention{
		{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "reason": "a person reads it"}},
		{Kind: "covers", Value: map[string]any{"scenario": "Addition kept", "reason": "a person reads it"}},
		{Kind: "note", Value: "proof: none — no acceptance test applies to this issue."},
	})
	if code != 0 {
		said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
		t.Fatalf("Post = %d, want 0; its verdict:\n%s", code, said)
	}
	comment, _, opened := issueComment(t, runDir)
	if !strings.Contains(strings.ToLower(comment), "no frozen test") {
		t.Errorf("proof none with no test does not say no frozen test:\n%s", comment)
	}
	if opened {
		t.Error("a Draft opened for a proof none with no test")
	}
}

// One message: given one tester run (two guards and `proof: none`), when
// it ends, then the issue comment and the Draft name the same tests: the
// comment never says no frozen test beside guards it declares, and a
// Draft opened names each test the comment names, and no other.
func TestIssueCommentAndDraftNameTheSameTests(t *testing.T) {
	_, runDir := guardPost(t, noneAnswer())
	comment, draft, opened := issueComment(t, runDir)
	if strings.Contains(strings.ToLower(comment), "no frozen test") {
		t.Errorf("the comment says no frozen test, the run declares two guards (Draft opened: %v):\n%s", opened, comment)
	}
	if opened {
		for _, id := range guardIDs {
			if strings.Contains(comment, id) != strings.Contains(draft, id) {
				t.Errorf("%q is named in the comment: %v, in the Draft: %v\ncomment:\n%s\nDraft:\n%s",
					id, strings.Contains(comment, id), strings.Contains(draft, id), comment, draft)
			}
		}
	} else {
		for _, id := range guardIDs {
			if !strings.Contains(comment, id) {
				t.Errorf("no Draft, and the comment does not name the guard %q it freezes:\n%s", id, comment)
			}
		}
	}
}
