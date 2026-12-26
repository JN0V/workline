package developer

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
)

// A proof with no code of its own (a merge the engine proves) is not
// sorted: the base it would run is the same tree.
func TestNoPatchesNotSorted(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"}, nil)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	p, _ := Prove(repo, "HEAD", nil, nil, nil, Settings{})
	if p.Result != devmark.Red || !slices.Equal(p.Red, []string{"T.base"}) || len(p.OnBase) > 0 {
		t.Fatalf("got %+v, want red, unsorted by the base", p)
	}
}

// A merge proven as it is, main's tip in conflict with it, is sorted
// against the main it holds, never against that tip.
func TestAsIsSortedOnTheMainItHolds(t *testing.T) {
	run := contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"}
	testerGives(t, run, run, nil)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	held := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "-b", "branch")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "the merge")
	merge := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "main")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "main moves")
	p, _ := Prove(repo, merge, nil, nil, nil, Settings{sortCommit: true, asIs: held})
	if p.At != merge || p.Base != held || p.Result != devmark.Green {
		t.Fatalf("got %+v, want it run on %s, sorted on %s", p, merge, held)
	}
}
