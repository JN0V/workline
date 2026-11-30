package reviewer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/verdict"
)

const (
	policyBase = "# Policy\n\nRead the diff.\n"
	policyHead = "# Policy\n\nRead the diff.\nRead it twice.\n"
)

// boundsFixture is a pull request that changes two files: a policy page
// CODEOWNERS gives an owner (the author may not change it), and a code file
// nothing guards. It returns the repo and the state of the review.
func boundsFixture(t *testing.T) (string, state) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GITLAB_CI", "")
	t.Setenv("WORKLINE_FORGE", "")
	t.Setenv("WORKLINE_ROLE", "reviewer")
	t.Setenv("WORKLINE_ROLES_DIR", t.TempDir())
	files := map[string]string{}
	files[".github/CODEOWNERS"] = "roles/reviewer/policy.md @alice\n"
	files["roles/reviewer/policy.md"] = policyBase
	files["calc/mean.go"] = calcGo
	files[".workline/roles/reviewer/lenses/correctness.md"] = "Find what the change breaks.\n"
	repo := gitRepo(t, files)
	run, commit := gitSteps(t, repo)
	base := run("rev-parse", "HEAD")
	commit("roles/reviewer/policy.md", policyHead)
	head := commit("calc/mean.go", strings.Replace(calcGo, "sum(values) / len(values)", "sum(values) / (len(values) + 1)", 1))
	changed, err := changedFiles(repo, base, head)
	if err != nil {
		t.Fatal(err)
	}
	change, err := readChange(repo, base, head, changed)
	if err != nil {
		t.Fatal(err)
	}
	return repo, state{Head: head, From: base, Base: base, Lenses: []string{"correctness"}, Change: change}
}

// verifiedOn is an important correctness finding a judge verified, on the
// change's line of a file.
func verifiedOn(file string, line int, quote string) Finding {
	return Finding{Lens: "correctness", Severity: "important", Title: "The line is wrong", Why: "it gives the wrong answer",
		Where: file + ":" + strconv.Itoa(line), On: line, Related: true, Side: onHead, Cause: Quote{Path: file, Quote: quote},
		Verified: "verified, independence: model (a → b)", Level: "model"}
}

// Guarded file, a person's:
// Given a pull request whose finding asks a change to a file CODEOWNERS
// keeps from the author,
// When the reviewer reports it,
// Then it is listed for a person, not a block, and the developer gets no
// round for it.
//
// The judge's yes does not make it a block either.
func TestFindingOnAGuardedFileIsListedForAPersonNotABlock(t *testing.T) {
	repo, st := boundsFixture(t)
	s := Settings{AIFindings: Gate{All: "block"}}
	f := verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")
	v, _, err := settled(t.TempDir(), repo, s, st, candidates{Related: []Finding{f}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status == verdict.Block {
		t.Errorf("status = %s, want a pass: no round for a file the author may not change; findings: %+v", v.Status, v.Findings)
	}
	if len(v.Record.Blocks) != 0 {
		t.Errorf("blocks recorded: %+v, want none", v.Record.Blocks)
	}
	listed := false
	for _, x := range v.Findings {
		if x.Level == "" || x.Level == "block" {
			t.Errorf("a finding that blocks: %+v", x)
		}
		if x.Level == "question" && (strings.Contains(x.Where, "policy.md") || strings.Contains(x.Message, "policy.md")) {
			listed = true
		}
	}
	if !listed {
		t.Errorf("the finding on the guarded file is listed for a person in no line: %+v", v.Findings)
	}
}

// The author's own file blocks:
// Given a correctness finding on a file the author changed and may change,
// When it is verified,
// Then it blocks as today.
func TestFindingOnTheAuthorsOwnFileStillBlocks(t *testing.T) {
	repo, st := boundsFixture(t)
	s := Settings{AIFindings: Gate{All: "block"}}
	f := verifiedOn("calc/mean.go", 5, "sum(values) / (len(values) + 1)")
	v, _, err := settled(t.TempDir(), repo, s, st, candidates{Related: []Finding{f}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Block {
		t.Errorf("status = %s, want block: %+v", v.Status, v.Findings)
	}
	if len(v.Record.Blocks) != 1 || v.Record.Blocks[0].Where != f.Where {
		t.Errorf("blocks recorded: %+v, want the finding at %s", v.Record.Blocks, f.Where)
	}
}

// The judge knows the bounds:
// Given a finding on a file CODEOWNERS keeps from the author,
// When the judge weighs it,
// Then it is told the author's bounds (what the author may not change).
func TestJudgeIsToldTheAuthorsBoundsOnAGuardedFile(t *testing.T) {
	repo, st := boundsFixture(t)
	f := verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")
	f.Verified, f.Level = "", ""
	c := candidates{Related: []Finding{f}}
	runDir, n := t.TempDir(), 0
	if err := askJudges(runDir, repo, Settings{JudgeLinesMax: 200, AIFindings: Gate{All: "block"}}, st, &c, &n); err != nil {
		t.Fatal(err)
	}
	if len(c.Asked) != 1 {
		t.Fatalf("judges asked: %v, want one", c.Asked)
	}
	var asked struct{ Question, Material string }
	if err := readJSON(filepath.Join(runDir, "in", "judge", "01", "question.yaml"), &asked); err != nil {
		t.Fatal(err)
	}
	given := strings.ToLower(asked.Question + "\n" + asked.Material)
	for _, want := range []string{"codeowners", "author's"} {
		if !strings.Contains(given, want) {
			t.Errorf("the judge is not told the author's bounds (%q missing):\n%s", want, given)
		}
	}
}
