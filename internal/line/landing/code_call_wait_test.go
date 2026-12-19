package landing

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner"
)

// waitCalls sets up a developer's fix pull request on the local forge,
// weighed at `normal`, its issue a bug. It gives push (a new commit on
// the branch, its head), review (the reviewer's summary on a head, its
// lenses owed or not), weighOnce and calls (the comments that call a
// person, in order).
func waitCalls(t *testing.T) (push func() string, review func(head string, owed bool), weighOnce func(), calls func() []string) {
	t.Helper()
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	repo, run, write := gitRepo(t)
	write("a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "first")
	run("branch", "workline/developer/1")
	pushes := 0
	push = func() string {
		t.Helper()
		run("checkout", "-q", "workline/developer/1")
		pushes++
		write("b.txt", fmt.Sprintf("b, push %d\n", pushes))
		run("add", "b.txt")
		run("commit", "-q", "-m", "fix: b", "-m", runner.OwnTrailer+": developer")
		head := run("rev-parse", "HEAD")
		run("checkout", "-q", "main")
		return head
	}
	push()

	l := &forge.Local{Repo: repo}
	if _, err := l.Open("a bug", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "fix: b", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	target := forge.Target{Kind: "merge-request", ID: id}
	record := "**The developer's record**\n\n" + devmark.Act{Act: "code", Issue: 1}.Line()
	if err := l.Comment(target, record, forge.Marker("sticky=developer/"+devmark.RecordKey)); err != nil {
		t.Fatal(err)
	}
	review = func(head string, owed bool) {
		t.Helper()
		summary := "**workline reviewer** — verdict pass.\n\n<!-- workline:at head=" + head + " -->"
		if owed {
			summary += "\n<!-- workline:record reviewed=x runs=1 owed=all -->"
		}
		if err := l.Sticky(target, summary, forge.Marker("sticky=reviewer/summary"), true); err != nil {
			t.Fatal(err)
		}
	}
	n := &normal{local: true, app: forge.LocalApp, steers: func(string) string { return "" }, alone: []string{"records", "derived", "docs", "fix"}}
	o := FollowOptions{Repo: repo, Base: "main", Merge: runner.MergeNormal}
	weighOnce = func() {
		t.Helper()
		mr, err := l.MergeRequest(id)
		if err != nil {
			t.Fatal(err)
		}
		line, err := weigh(l, l, o, true, mr, &runner.Result{}, map[string]kept{}, n)
		if err != nil {
			t.Fatal(err)
		}
		if line != nil {
			t.Fatalf("a pull request that waits was accepted: %+v", line)
		}
	}
	calls = func() []string {
		t.Helper()
		all, err := l.Comments(target)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range all {
			if strings.Contains(c, "workline:call=") {
				out = append(out, c)
			}
		}
		return out
	}
	return push, review, weighOnce, calls
}

// Once a wait
// Given a pull request waiting for its first review (its lenses owed),
// When the developer pushes twice, each head's wait saying its own short SHA,
// Then the person gets one call, not three.
func TestCallOncePerWaitAcrossPushes(t *testing.T) {
	push, review, weighOnce, calls := waitCalls(t)
	head := push()
	review(head, true)
	weighOnce()
	for range 2 {
		head = push()
		review(head, true)
		weighOnce()
	}
	got := calls()
	if len(got) != 1 {
		t.Fatalf("%d calls after a wait and two pushes, want one: %q", len(got), got)
	}
	if !strings.Contains(got[0], "waits for the reviewer's verdict on its head") {
		t.Errorf("the call does not say it waits for the reviewer's verdict: %q", got[0])
	}
}

// Asked again
// Given a wait that asked the reviewer's verdict (A), then a person's yes on an
// unreproduced fix (B), then the reviewer's verdict again (A),
// When the third wait starts,
// Then A is called again: three calls, in that order.
func TestCallAgainWhenAWaitIsAskedAgain(t *testing.T) {
	push, review, weighOnce, calls := waitCalls(t)
	head := push()
	review(head, true)
	weighOnce()
	review(head, false)
	weighOnce()
	review(head, true)
	weighOnce()
	got := calls()
	if len(got) != 3 {
		t.Fatalf("%d calls after A, B, A, want three: %q", len(got), got)
	}
	for i, want := range []string{"waits for the reviewer's verdict on its head", "this fix waits for your yes", "waits for the reviewer's verdict on its head"} {
		if !strings.Contains(got[i], want) {
			t.Errorf("call %d does not hold %q: %q", i+1, want, got[i])
		}
	}
}
