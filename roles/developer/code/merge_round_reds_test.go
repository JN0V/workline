package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/contract"
	"github.com/JN0V/workline/internal/intent"
	"github.com/JN0V/workline/internal/kit/devmark"
	"github.com/JN0V/workline/internal/kit/verdict"
)

// mergeRoundProof runs the developer's merge round post on a merge of a
// branch and main that conflicted on a.txt, whose agent settled it: the
// repository holds files from its first commit. The project's tests give
// change on the merge, and base on main's tip or the branch's head, the
// merge's parents. It says whether the merge is pushed (the answer
// names the merge to apply) and gives the round's comment.
func mergeRoundProof(t *testing.T, files map[string]string, change, base contract.TestOutcome) (pushed bool, comment string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("WORKLINE_FORGE", "")
	t.Setenv("WORKLINE_ROLES_DIR", "../..")
	files["a.txt"] = "one\n"
	repo := gitRepo(t, files)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "checkout", "-q", "-b", "workline/developer/3")
	write("branch\n")
	gitIn(t, repo, "commit", "-q", "-am", "branch change")
	head := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "main")
	write("main\n")
	gitIn(t, repo, "commit", "-q", "-am", "main change")
	main := gitIn(t, repo, "rev-parse", "HEAD")
	gitIn(t, repo, "checkout", "-q", "--detach", head)
	write("branch and main\n")
	gitIn(t, repo, "commit", "-q", "-am", "settled")
	settledAt := gitIn(t, repo, "rev-parse", "HEAD")

	r := contract.NewRegistry()
	r.Join("tester", contract.Role{Tests: &contract.Tests{
		CommandRuns: func(string, string, map[string]any) (string, *verdict.Finding, error) {
			return "fake", nil, nil
		},
		Settings: func(map[string]any) (contract.TestSettings, error) {
			return contract.TestSettings{Command: "fake"}, nil
		},
		OnChange: func(dir, rev string, _ []intent.Intention, _ contract.TestSettings, _ time.Time, _ contract.TestScope) (contract.TestOutcome, *verdict.Finding) {
			o := change
			if sha := gitIn(t, dir, "rev-parse", rev+"^{commit}"); sha == main || sha == head {
				o = base
			}
			o.At, o.Runs = rev, 1
			return o, nil
		},
	}})
	t.Cleanup(contract.UseForTest(r))

	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bounds, err := json.Marshal(Bounds{Issue: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", boundsFile), bounds, 0o644); err != nil {
		t.Fatal(err)
	}
	rd := round{MR: 4, Branch: "workline/developer/3", Record: devmark.Act{Act: "code", Issue: 3}, At: head, Merge: main, Base: settledAt, Conflicts: []string{"a.txt"},
		Asked: []devmark.Asked{{Key: "conflict|" + main, Where: "main", Holds: conflictHolds, Text: "conflicts with main in a.txt"}}}
	if code := mergePost(runDir, repo, Settings{}, rd); code != 0 {
		t.Fatalf("mergePost exited %d", code)
	}

	_, statErr := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml"))
	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range out {
		if m, ok := in.Value.(map[string]any); ok && in.Kind == "comment" && m["sticky"] == "round" {
			comment, _ = m["body"].(string)
		}
	}
	if comment == "" {
		t.Fatalf("no round comment among the intentions: %+v", out)
	}
	return statErr == nil, comment
}

// Pending case, merge settled
// Given a merge round whose agent settled the conflict, and a
// conformance case listed pending that the proof reports red,
// When the round ends,
// Then the merge is pushed, and its comment says the case is pending,
// not counted.
func TestMergeRoundPendingCaseIsNotCounted(t *testing.T) {
	const pendingCase = "github.com/JN0V/workline/tests/conformance.TestConformance/routing/ready-overlap-gone-wait-said"
	red := contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{pendingCase}, Exit: "exit status 1"}
	pushed, comment := mergeRoundProof(t, map[string]string{
		"tests/conformance/pending.txt": "# Cases the engine does not pass yet.\nrouting/ready-overlap-gone-wait-said\n",
	}, red, red)
	if !pushed {
		t.Fatalf("a pending case red stopped the merge, nothing pushed, want the merge pushed:\n%s", comment)
	}
	for _, want := range []string{"ready-overlap-gone-wait-said", "pending", "not counted"} {
		if !strings.Contains(comment, want) {
			t.Errorf("the round's comment lacks %q, want the case said pending, not counted:\n%s", want, comment)
		}
	}
}

// Base red, merge settled
// Given a test red on main and red on the merge,
// When the merge round proves the merge,
// Then it is not counted, the merge is pushed, and the comment names it
// red on the base too.
func TestMergeRoundBaseRedIsNotCounted(t *testing.T) {
	red := contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"}
	pushed, comment := mergeRoundProof(t, map[string]string{}, red, red)
	if !pushed {
		t.Fatalf("a test red on the base too stopped the merge, nothing pushed, want the merge pushed:\n%s", comment)
	}
	on := strings.Join(linesWith(comment, "red on the base too"), "\n")
	if !strings.Contains(on, "T.base") {
		t.Errorf("the round's comment does not name T.base as red on the base too:\n%s", comment)
	}
}

// Its own red pushed, said (#2556)
// Given a test green on main and red on the merge,
// When the merge round proves it,
// Then the merge is pushed all the same, and its comment names the red
// and leaves it to the next round.
func TestMergeRoundOwnRedIsPushedAndSaid(t *testing.T) {
	pushed, comment := mergeRoundProof(t, map[string]string{},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.own"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok", "T.own"}})
	if !pushed {
		t.Errorf("a test the merge turns red stopped the merge, nothing pushed, want it pushed with its red said:\n%s", comment)
	}
	if !strings.Contains(comment, "T.own") || !strings.Contains(comment, "the next round fixes them") || strings.Contains(comment, "Nothing pushed") {
		t.Errorf("the round's comment does not name T.own and leave it to the next round:\n%s", comment)
	}
}
