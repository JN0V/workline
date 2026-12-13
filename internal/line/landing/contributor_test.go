package landing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A contributor's pull request reaches admit with no review read when its
// verdict had not passed (weighContributor): a verdict passed since, read
// by admit, never accepts it, so the reviewer's open findings and the
// head it read are never skipped (the review of #2893, F1).
func TestAdmitContributorWithNoReviewNeverAccepts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"merge-requests":[{"id":7,"branch":"feat/sessions","base":"main","author":"dana","labels":[],"comments":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	tip := "1a8e5a4238f3b67c0f2a3581de6564020f9e3d4d"
	hand := map[string]kept{tip: {class: verdictPass, why: "the line passed, every agent's review whole"}}
	var said []string
	w := weighed{mr: forge.MergeRequest{ID: 7, Branch: "feat/sessions", Author: "dana", Here: true}, tip: tip, e: &inLine{},
		say: func(rule, _, msg string) { said = append(said, rule+": "+msg) }}
	waited := ""
	waits := func(_, why string) (*inLine, error) { waited = why; return nil, nil }
	n := &normal{app: "workline-bot", committer: "workline-bot"}
	got, err := admit(f, f, FollowOptions{Merge: "normal"}, w, n, hand, waits, kindContributor, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil || !strings.Contains(waited, "the next run reads the review") {
		t.Errorf("admit with no review read: in line %v, waited %q, said %q; want a wait", got, waited, said)
	}
	if ok, _, _ := f.AcceptedOn(tip); ok {
		t.Errorf("workline/accepted set on %s with no review read", tip)
	}
	// The same pull request with its review read is accepted: the test
	// holds the guard, not a fake that accepts nothing.
	waited = ""
	if _, err := admit(f, f, FollowOptions{Merge: "normal"}, w, n, hand, waits, kindContributor, "opened and pushed by dana, the reviewer's summary on its head 1a8e5a4"); err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := f.AcceptedOn(tip); !ok || waited != "" {
		t.Errorf("reviewed: accepted %t, waited %q, said %q; want accepted", ok, waited, said)
	}
}
