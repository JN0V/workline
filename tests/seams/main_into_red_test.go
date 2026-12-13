package seams

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/runner"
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
	w.git("commit", "-q", "-m", "fix: the token's lifetime", "-m", runner.OwnTrailer+": developer")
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
// blocks, with the findings its run gave.
func blocks(t *testing.T, l *forge.Local, head, role string, found ...verdict.Finding) {
	t.Helper()
	if _, err := landing.KeepVerdict(l, landing.HeadVerdict{Head: head, Status: verdict.Block, Findings: found,
		Steps: []landing.StepStatus{{Name: role, Status: verdict.Block, Findings: found}}}); err != nil {
		t.Fatal(err)
	}
}

// follows runs `workline follow` with the project's merge policy, and
// gives the branch's tip after it.
func follows(t *testing.T, w *world) string {
	t.Helper()
	res := landing.Follow(landing.FollowOptions{Repo: w.repo, Forge: "local", Base: "main", RolesDir: rolesDir, Merge: runner.MergeNormal})
	if res.Status != verdict.Pass {
		t.Fatalf("follow: %s (%s), %+v", res.Status, res.Summary, res.Findings)
	}
	return w.git("rev-parse", "workline/developer/1")
}

// saysBehind checks the pull request says it is behind main, at main's
// tip: the engine merged nothing into it.
func saysBehind(t *testing.T, w *world, l *forge.Local) {
	t.Helper()
	comments, err := l.Comments(forge.Target{Kind: "merge-request", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	tip := w.git("rev-parse", "--short=7", "main")
	if said := strings.Join(comments, "\n"); !strings.Contains(said, "**Behind main, not brought up to date**") || !strings.Contains(said, tip) {
		t.Errorf("the pull request does not say it is behind main at %s: %q", tip, said)
	}
}

// Seam 4 is a role's block against the merge of main. The normal
// hand-off (decision 12 of ADR-0078): keeping a branch current is its
// developer's, so the engine only says a red pull request is behind
// main. A pull request the tester blocks, behind main, keeps its head,
// and says it is behind; main moving again, it still keeps it.
func TestSeam4_NormalARedRequestBehindMainIsSaidBehind(t *testing.T) {
	wrong := verdict.Finding{Rule: "tester-test-wrong", Where: "auth_test.go", Level: "block", Message: "the test fails on a line main has since changed"}
	w, l, head := redRequest(t)
	blocks(t, l, head, "tester", wrong)
	if after := follows(t, w); after != head {
		t.Fatalf("main was merged into the red pull request: %s then %s", head, after)
	}
	saysBehind(t, w, l)
	w.mainMoves("d.txt")
	if again := follows(t, w); again != head {
		t.Errorf("main, moved again, was merged into the red pull request: %s then %s", head, again)
	}
	saysBehind(t, w, l)
}

// documentalistOn2625 are the findings of the documentalist's run on
// pull request #2625, by the rules its kept verdict held on 2026-12-02:
// one stops the role, the doc's `checked` set to a commit of the branch;
// the seven others are said beside it. Its run gives them all with no
// level, so the kept verdict holds the eight rules, none marked as the
// one that blocks, none as the branch's own doing.
var documentalistOn2625 = []verdict.Finding{
	{Rule: "derived-behind", Where: "README.md", Message: "1 derived block(s) no longer match what their command gives on this branch; left as they are, regenerated on the default branch after the merge (gardening)"},
	{Rule: "folder-too-long", Where: "docs/spec", Message: "its docs hold 3701 lines; the budget is 2000 per folder"},
	{Rule: "suspect", Where: "docs/spec/role-outcome.md", Message: "internal/engine changed since it was checked"},
	{Rule: "section-too-long", Where: "docs/spec/routing.md", Message: "412 words; the budget is 400 per section"},
	{Rule: "sources-too-wide", Where: "docs/spec/role-outcome.md", Message: "judging it in parts would take 97 parts, past parts-max (8)"},
	{Rule: "links-not-checked", Where: "docs/spec/backlog-acts/refine-body.md", Message: "2 link(s) to other sites not checked: that needs the network"},
	{Rule: "checked-not-ancestor", Where: "docs/spec/backlog-acts/refine-body.md", Message: "`checked` names d2e340e5, a commit the base e4afc6f4352f does not hold: a squash merge drops it; name a commit of the default branch"},
	{Rule: "doc-too-long", Where: "docs/spec/routing.md", Message: "312 lines; the budget is 200: split whole parts into linked pages"},
}

// The incident (#2697), the documentalist's block:
// pull request #2625 was red on a block its own branch causes, a doc's
// `checked` set to a commit of the branch. Main cannot fix that: when
// main moves, it is not merged in. On 2026-12-02 it was, 11 times, the
// red the same each time.
func TestSeam4_IncidentMainIsNotMergedIntoARedItCannotFix(t *testing.T) {
	w, l, head := redRequest(t)
	blocks(t, l, head, "documentalist", documentalistOn2625...)
	if after := follows(t, w); after != head {
		t.Errorf("main was merged into a pull request red on its own branch's `checked`: %s then %s", head, after)
	}
	saysBehind(t, w, l)
}
