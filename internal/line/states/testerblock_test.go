package states

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// failingCalls is the local forge with every call refused: a new comment
// carrying a call's marker fails, as a forge error does.
type failingCalls struct{ *forge.Local }

func (f failingCalls) Comment(t forge.Target, body, marker string) error {
	if strings.Contains(marker, "workline:call=") {
		return errors.New("the forge is down")
	}
	return f.Local.Comment(t, body, marker)
}

// A call that failed is called again (#2350, Blocked again on the next
// head): given the tester block said on a head, and the same block on the
// next head whose call the forge refused, when the line runs again, then
// the call is posted.
func TestTesterBlockCallRetriedAfterAFailure(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "") // in CI, the local forge refuses writes
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	git("checkout", "-q", "-b", "workline/developer/1")
	git("commit", "-q", "--allow-empty", "-m", "one")

	l := &forge.Local{Repo: repo}
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "feat: one", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	mr, err := l.MergeRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	target := forge.Target{Kind: "merge-request", ID: id}
	const why = "red: the line's verdict on its head is block (tester block): check-error"
	block := func() string {
		t.Helper()
		head := TipOf(repo, mr.Branch)
		if err := l.KeepVerdict(head, "red", why); err != nil {
			t.Fatal(err)
		}
		return head
	}
	calls := func() int {
		t.Helper()
		comments, err := l.Comments(target)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, c := range comments {
			if strings.Contains(c, "workline:call=tester-blocked") {
				n++
			}
		}
		return n
	}

	block()
	if err := testerBlockSaid(l, repo, mr); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "--allow-empty", "-m", "two")
	second := block()
	if err := testerBlockSaid(failingCalls{l}, repo, mr); err == nil {
		t.Fatal("the call the forge refused was not said failed")
	}
	if n := calls(); n != 0 {
		t.Fatalf("%d calls after the refused one, want 0", n)
	}
	if err := testerBlockSaid(l, repo, mr); err != nil {
		t.Fatal(err)
	}
	if n := calls(); n != 1 {
		t.Fatalf("the refused call was not posted again on the next run: %d calls, want 1", n)
	}
	comments, err := l.Comments(target)
	if err != nil {
		t.Fatal(err)
	}
	if head, _ := lastTesterBlock(comments); head != second {
		t.Errorf("the state comment says %s, want the new head %s", head, second)
	}
}
