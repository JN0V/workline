package states

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// applyFailureLocal is a local forge on a new repository, apart from the
// machine's git settings and a CI's.
func applyFailureLocal(t *testing.T) (*forge.Local, string) {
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

func issueComments(t *testing.T, l *forge.Local, id int) string {
	t.Helper()
	cs, err := l.Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(cs, "\n")
}

// A failure that is no engine error is of kind run, whatever its text
// says (#2402): only the engine's own "the diff does not apply" is apply.
func TestCountApplyFailureNoEngineErrorIsOfKindRun(t *testing.T) {
	l, repo := applyFailureLocal(t)
	id, err := l.Open("An issue", "Its body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	res := &Result{Woke: map[int]string{id: "developer"},
		States: []StateWrite{{Issue: id, Runs: []string{"runs/developer-1"}, Record: Record{State: "ready", Body: "abc"}}}}
	if err := CountApplyFailure(l, repo, res, "not pushed: the diff does not apply, said the hook", "developer-1", false); err != nil {
		t.Fatal(err)
	}
	if all := issueComments(t, l, id); !strings.Contains(all, "fail (run)") || !strings.Contains(all, `"by":{"run":1}`) {
		t.Errorf("the failure is not counted as of kind run:\n%s", all)
	}
	if err := CountApplyFailure(l, repo, res, "the diff does not apply: lib.sh", "developer-1", true); err != nil {
		t.Fatal(err)
	}
	if all := issueComments(t, l, id); !strings.Contains(all, "fail (apply)") {
		t.Errorf("the engine's error lost its kind:\n%s", all)
	}
}

// A block of the failed run's own issue is written, its failure not
// counted; a state of another issue, no block, is written as WriteStates
// writes it (#2402).
func TestCountApplyFailureWritesTheOtherStates(t *testing.T) {
	l, repo := applyFailureLocal(t)
	own, err := l.Open("An issue", "Its body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := l.Open("Another issue", "Its other body.", []string{"workline:ready"})
	if err != nil {
		t.Fatal(err)
	}
	res := &Result{Woke: map[int]string{own: "developer", other: "tester"}, States: []StateWrite{
		{Issue: own, Runs: []string{"runs/developer-1"}, Blocked: "its hops passed the cap",
			Record: Record{State: BlockedState, From: "ready", Body: "abc"}},
		{Issue: other, Runs: []string{"runs/tester-1"}, Record: Record{State: "ready", Body: "def"}},
	}}
	if err := CountApplyFailure(l, repo, res, "remote: no pushes today", "developer-1", false); err != nil {
		t.Fatal(err)
	}
	is, err := l.Issue(own)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(is.Labels, "workline:blocked") {
		t.Errorf("the failed run's issue is not blocked: %v", is.Labels)
	}
	if all := issueComments(t, l, own); !strings.Contains(all, "its hops passed the cap") || strings.Contains(all, "no pushes today") {
		t.Errorf("the block is not written alone on the failed run's issue:\n%s", all)
	}
	if all := issueComments(t, l, other); !strings.Contains(all, `"body":"def"`) || strings.Contains(all, "no pushes today") {
		t.Errorf("the other issue's state is not written as it is:\n%s", all)
	}
}
