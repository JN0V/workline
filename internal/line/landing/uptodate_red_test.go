package landing

import (
	"os"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// A red pull request behind main (#2697, decision 12 of ADR-0078):
// given a developer pull request red at the tester, when main moves,
// then the engine merges nothing into it: its branch stays at its head,
// and the pull request says it is behind main, keeping it current being
// its developer's; nor does it wait for a person's label because of it.
func TestWeighSaysBehindForATesterBlock(t *testing.T) {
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
	run("checkout", "-q", "-b", "workline/developer/1")
	write("b.txt", "b\n")
	run("add", "b.txt")
	run("commit", "-q", "-m", "fix: b", "-m", runner.OwnTrailer+": developer")
	head := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")
	write("c.txt", "the tester's fix\n")
	run("add", "c.txt")
	run("commit", "-q", "-m", "fix: the tester's bug")
	baseTip := run("rev-parse", "HEAD")

	l := &forge.Local{Repo: repo}
	if _, err := l.Open("an issue", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "fix: b", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Comment(forge.Target{Kind: "merge-request", ID: id}, "**The developer's record**\n\n<!-- workline:developer-act {\"act\":\"code\",\"issue\":1} -->", forge.Marker("sticky=developer/code")); err != nil {
		t.Fatal(err)
	}
	mr, err := l.MergeRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	hand := map[string]kept{head: {class: verdictRed, why: "the line's verdict on its head is block (tester): tester-test-wrong", rules: []string{"tester-test-wrong"}}}
	n := &normal{local: true, app: forge.LocalApp, steers: func(string) string { return "" }, alone: []string{"records", "derived", "docs", "fix"}}
	o := FollowOptions{Repo: repo, Base: "main", Merge: runner.MergeNormal}
	res := &runner.Result{}
	if _, err := weigh(l, l, o, true, mr, res, hand, n); err != nil {
		t.Fatal(err)
	}

	if tip := run("rev-parse", "workline/developer/1"); tip != head {
		t.Fatalf("main was merged into a red pull request: %s then %s; findings %+v", head, tip, res.Findings)
	}
	comments, err := l.Comments(forge.Target{Kind: "merge-request", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if said := strings.Join(comments, "\n"); !strings.Contains(said, "**Not merged: behind main**") || !strings.Contains(said, runner.Short(baseTip)) {
		t.Errorf("the pull request does not say it is behind main at %s: %q", runner.Short(baseTip), said)
	}
	for _, f := range res.Findings {
		if f.Rule == "waits-for-a-yes" || f.Rule == "label-ignored" {
			t.Errorf("finding %s (%s): the pull request waits for a person's label because of the update", f.Rule, f.Message)
		}
		if f.Level == verdict.Block {
			t.Errorf("blocking finding %+v", f)
		}
	}
}
