package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
)

// applyFailureForge is the local forge of a new git repository, kept apart
// from the machine's git settings and from a CI that refuses its writes.
func applyFailureForge(t *testing.T) (*forge.Local, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	return &forge.Local{Repo: repo}, repo
}

// applyFailed counts the failure of the apply of run, which the line ran
// for issue id, its own findings being own; others are the states the same
// result writes on other issues.
func applyFailed(t *testing.T, repo string, id int, run string, own []verdict.Finding, others ...states.StateWrite) *runner.Result {
	t.Helper()
	res := &runner.Result{Status: verdict.Block, Findings: own}
	l := &states.Result{Forge: "local", Woke: map[int]string{id: "developer"}}
	l.States = append(l.States, states.StateWrite{Issue: id, Runs: []string{run}, Record: states.Record{State: "ready", Body: "abc123"}})
	for _, o := range others {
		l.States = append(l.States, o)
		l.Woke[o.Issue] = "tester"
	}
	countApplyFailure(res, l, repo, run, own)
	for _, f := range res.Findings {
		if f.Rule == "state-unwritten" {
			t.Fatalf("the failure is not counted: %s", f.Message)
		}
	}
	return res
}

// A failed push is said
// Given a role's run that ended well,
// When its apply fails because the branch is not pushed (no finding of the
// failed run is an engine-error),
// Then the issue's state comment says the apply failed, what it printed,
// and when the line tries again.
func TestApplyFailureOfAPushIsSaidOnTheIssue(t *testing.T) {
	l, repo := applyFailureForge(t)
	id, err := l.Open("An issue", "Its body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	printed := "remote: push refused by the hook: no pushes today"
	own := []verdict.Finding{
		{Rule: "note", Level: "warn", Message: "a warning that is not the failure"},
		{Rule: "push-refused", Level: "error", Message: printed},
	}
	applyFailed(t, repo, id, filepath.Join(repo, "runs", "developer-1"), own)
	comments, err := l.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(comments, "\n")
	for _, want := range []string{
		"saw the developer's run on this issue fail (run)",
		printed,
		"the line runs the developer again on it from",
		"1 of 2 tries",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("the issue's comment lacks %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "a warning that is not the failure") {
		t.Errorf("the comment says a warning, not the first error:\n%s", all)
	}
}

// Counted to a block
// Given an issue whose apply failed the same way three times,
// When the line runs again,
// Then the failures are counted in its record and its comment says its
// tries are spent and that it goes to Blocked for a person, the failure
// said.
func TestApplyFailureThreeTimesSpendsItsTries(t *testing.T) {
	l, repo := applyFailureForge(t)
	id, err := l.Open("An issue", "Its body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	printed := "remote: push refused by the hook: no pushes today"
	own := []verdict.Finding{{Rule: "push-refused", Level: "error", Message: printed}}
	for range 3 {
		applyFailed(t, repo, id, filepath.Join(repo, "runs", "developer-1"), own)
	}
	comments, err := l.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(comments, "\n")
	for _, want := range []string{
		`"by":{"run":3}`,
		"its tries are spent",
		"Blocked",
		printed,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("after three failures the issue's comment lacks %q:\n%s", want, all)
		}
	}
}

// A block kept
// Given a run whose result blocks another issue,
// When its apply fails,
// Then that block is written all the same: the other issue is moved to
// Blocked with its reason said, and the failed run's issue says its failure.
func TestApplyFailureKeepsABlockOfAnotherIssue(t *testing.T) {
	l, repo := applyFailureForge(t)
	id, err := l.Open("An issue", "Its body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := l.Open("Another issue", "Its other body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	why := "its hops passed the cap"
	block := states.StateWrite{Issue: other, Blocked: why,
		Record: states.Record{State: states.BlockedState, From: "ready", Body: "def456"}}
	printed := "remote: push refused by the hook: no pushes today"
	own := []verdict.Finding{{Rule: "push-refused", Level: "error", Message: printed}}
	applyFailed(t, repo, id, filepath.Join(repo, "runs", "developer-1"), own, block)

	is, err := l.Issue(other)
	if err != nil {
		t.Fatal(err)
	}
	if !slices_Contains(is.Labels, "workline:blocked") || slices_Contains(is.Labels, "workline:ready") {
		t.Errorf("the other issue's labels are %v, want it moved to workline:blocked", is.Labels)
	}
	theirs, err := l.Comments(forge.Target{Kind: "issue", ID: other})
	if err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(theirs, "\n"); !strings.Contains(all, "blocks this issue") || !strings.Contains(all, why) {
		t.Errorf("the other issue's comment does not say the block and why:\n%s", all)
	}
	ours, err := l.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(ours, "\n"); !strings.Contains(all, printed) {
		t.Errorf("the failed run's issue does not say its failure:\n%s", all)
	}
}

// slices_Contains says whether labels holds one.
func slices_Contains(labels []string, one string) bool {
	for _, l := range labels {
		if l == one {
			return true
		}
	}
	return false
}
