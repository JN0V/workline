package seams

import (
	"testing"

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/verdict"
)

// redRequest is the developer's pull request of a project kept on the
// local forge, one commit behind main, and the head the line judges.
func redRequest(t *testing.T) (w *world, l *forge.Local, head string) {
	t.Helper()
	w = newWorld(t, "forge: local\nmerge: {autonomy: normal}\n")
	const branch = "workline/developer/1"
	w.git("checkout", "-q", "-b", branch)
	w.write("docs/tech/auth.md", "---\nsources: [src/auth/token.go]\nchecked: "+w.git("rev-parse", "--short", "HEAD")+"\n---\n# Authentication\n")
	w.git("add", ".")
	w.git("commit", "-q", "-m", "fix: the token's lifetime", "-m", engine.OwnTrailer+": developer")
	head = w.git("rev-parse", "HEAD")
	w.git("checkout", "-q", "main")
	w.mainMoves("a.txt")

	l = &forge.Local{Repo: w.repo}
	if _, err := l.Open("The token's lifetime is wrong", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	id, err := l.OpenMergeRequest(branch, "main", "fix: the token's lifetime", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Comment(forge.Target{Kind: "merge-request", ID: id}, "**The developer's record**\n\n<!-- workline:developer-act {\"act\":\"code\",\"issue\":1} -->", forge.Marker("sticky=developer/code")); err != nil {
		t.Fatal(err)
	}
	return w, l, head
}

// mainMoves commits a change of another's to main.
func (w *world) mainMoves(file string) {
	w.t.Helper()
	w.write(file, "another's change\n")
	w.git("add", file)
	w.git("commit", "-q", "-m", "fix: "+file)
}

// blocks keeps, as the line that judged head does, its verdict: role
// blocks on rule.
func blocks(t *testing.T, l *forge.Local, head, role, rule, message string) {
	t.Helper()
	found := []verdict.Finding{{Rule: rule, Where: "docs/tech/auth.md", Level: "block", Message: message}}
	if _, err := engine.KeepVerdict(l, engine.HeadVerdict{Head: head, Status: verdict.Block, Findings: found,
		Steps: []engine.StepStatus{{Name: role, Status: verdict.Block, Findings: found}}}); err != nil {
		t.Fatal(err)
	}
}

// follows runs `workline follow` with the project's merge policy, and
// gives the branch's tip after it.
func follows(t *testing.T, w *world) string {
	t.Helper()
	res := engine.Follow(engine.FollowOptions{Repo: w.repo, Forge: "local", Base: "main", RolesDir: rolesDir, Merge: engine.MergeNormal})
	if res.Status != verdict.Pass {
		t.Fatalf("follow: %s (%s), %+v", res.Status, res.Summary, res.Findings)
	}
	return w.git("rev-parse", "workline/developer/1")
}

// Seam 4, a role's block against the merge of main (ADR-0067, #1513): a
// pull request the tester blocks, behind main, has main merged in, the
// line to run again on the new head; blocked again there, it is not
// merged into a second time while main stands.
func TestMainIsMergedIntoARedRequestOnceATip(t *testing.T) {
	w, l, head := redRequest(t)
	blocks(t, l, head, "tester", "tester-test-wrong", "the test fails on a line main has since changed")
	merged := follows(t, w)
	if merged == head {
		t.Fatalf("main, which moved, was not merged into the red pull request: its head stays %s", head)
	}
	w.git("merge-base", "--is-ancestor", "main", merged)
	blocks(t, l, merged, "tester", "tester-test-wrong", "the test fails on a line main has since changed")
	if again := follows(t, w); again != merged {
		t.Errorf("main, at the same tip, was merged in a second time: %s then %s", merged, again)
	}
}

// Seam 4, the documentalist's block against the merge of main (#2697):
// the pull request is red only on a block its own branch causes, a doc's
// `checked` set to a commit of the branch. Main cannot fix that: when
// main moves again, it is not merged in. On 2026-12-02 it was, 11 times
// on one pull request, the red the same each time.
func TestMainIsNotMergedIntoARedItCannotFix(t *testing.T) {
	t.Skip("red: #2697")
	const cause = "`checked` names d2e340e5, a commit the base e4afc6f4352f does not hold: a squash merge drops it; name a commit of the default branch"
	w, l, head := redRequest(t)
	blocks(t, l, head, "documentalist", "checked-not-ancestor", cause)
	if after := follows(t, w); after != head {
		t.Errorf("main was merged into a pull request red only on its own branch's `checked`: %s then %s", head, after)
	}
}
