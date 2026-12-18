package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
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

// Its own red pushed, the next round's
// Given a test green on main and red on the merge,
// When the merge round proves it,
// Then the merge is pushed, and the comment names T.own as the next
// round's to fix.
func TestMergeRoundOwnRedPushedForTheNextRound(t *testing.T) {
	pushed, comment := mergeRoundProof(t, map[string]string{},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.own"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok", "T.own"}})
	if !pushed {
		t.Errorf("a test the merge turns red stopped the merge, nothing pushed, want the merge pushed:\n%s", comment)
	}
	if next := strings.Join(linesWith(comment, "next round"), "\n"); !strings.Contains(next, "T.own") {
		t.Errorf("the round's comment does not name T.own as the next round's to fix:\n%s", comment)
	}
}

// The merge's red waits, then is asked again
// Given a merge round that pushed T.own red, then a round with no fix,
// When the next round is read while the issue waits, then once it is
// sent back at the head where it held, then at a person's new head,
// Then T.own is not asked while it waits, asked once sent back, and not
// asked at the person's head.
func TestMergeRedAskedAgainOnceSentBack(t *testing.T) {
	held, moved := "1111111aaaaaaa", "2222222bbbbbbb"
	a := devmark.Act{Rounds: []devmark.Round{
		{N: 1, Merge: "settled", Result: devmark.Red, Own: []string{"T.own"}},
		{N: 2, Result: "no-code", Bounds: "blocked"},
	}, Seen: []string{"merge-red|T.own"}, Widen: &devmark.Widen{At: held, Held: true}}
	if got := mergeReds("", held, a, false, nil); len(got) != 0 {
		t.Errorf("asked while the issue waits: %v, want nothing", got)
	}
	got := mergeReds("", held, a, true, nil)
	if len(got) != 1 || got[0].Where != "T.own" || got[0].Holds != mergeRedHolds {
		t.Errorf("sent back, asked %v, want T.own as the merge's red", got)
	}
	if got := mergeReds("", moved, a, true, nil); len(got) != 0 {
		t.Errorf("sent back after a person's commit, asked %v, want nothing", got)
	}
	a.Rounds = append(a.Rounds, devmark.Round{N: 3, Result: devmark.Green})
	if got := mergeReds("", "", a, true, nil); len(got) != 0 {
		t.Errorf("a green proof after it still asks %v, want nothing", got)
	}
}

// A frozen test the tester answered
// Given the merge's red in a frozen test, objected to,
// When the tester answers the objection on that test,
// Then the round is told to follow that answer, not to object again.
func TestMergeRedFrozenAnsweredNotObjectedAgain(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := gitRepo(t, map[string]string{"tests/test_frozen.sh": "test_frozen_lists\n", "tests/test_other.sh": "other\n"})
	head := gitIn(t, repo, "rev-parse", "HEAD")
	a := devmark.Act{Acceptance: []string{"tests/test_frozen.sh", "tests/test_other.sh"}, Rounds: []devmark.Round{
		{N: 1, Merge: "settled", Result: devmark.Red, Own: []string{"tests.test_frozen_lists"}},
		{N: 2, Result: "no-code", Bounds: "objected"},
	}, Widen: &devmark.Widen{At: head, Objected: true}}
	got := mergeReds(repo, head, a, true, []string{"tests/test_other.sh"})
	if len(got) != 1 || !strings.Contains(got[0].Detail, "object to it") {
		t.Fatalf("another test answered, asked %v, want the frozen test objected to", got)
	}
	got = mergeReds(repo, head, a, true, []string{"tests/test_frozen.sh"})
	if len(got) != 1 || strings.Contains(got[0].Detail, "object to it") || !strings.Contains(got[0].Detail, "follow that answer") {
		t.Errorf("its test answered, asked %v, want it told to follow the tester's answer", got)
	}
}

// The hand-off names the merge's red on the issue
// Given rounds at their cap asking the merge's red and a reviewer's
// finding,
// When the issue is handed to a person,
// Then its comment names the merge's red, not the finding, which stays
// on the pull request.
func TestHandOffNamesTheMergeRedOnTheIssue(t *testing.T) {
	r := round{MR: 2, Record: devmark.Act{Issue: 3}, Asked: []devmark.Asked{
		{Key: "correctness|a.go|x", Lens: "correctness", Where: "a.go", Holds: "blocks", Text: "a finding of the reviewer"},
		{Key: "merge-red|T.own", Where: "T.own", Holds: mergeRedHolds, Text: "red on the merge of the base, not on the base"},
	}}
	var issue, request string
	for _, in := range handOff(r, t.TempDir()) {
		m, _ := in.Value.(map[string]any)
		switch {
		case in.Kind == "comment" && m["issue"] == 3:
			issue, _ = m["body"].(string)
		case in.Kind == "comment" && m["sticky"] == "round":
			request, _ = m["body"].(string)
		}
	}
	if !strings.Contains(issue, "the merge's red `T.own`") || strings.Contains(issue, "a finding of the reviewer") {
		t.Errorf("the issue's comment does not name the merge's red alone:\n%s", issue)
	}
	if !strings.Contains(request, "the merge's red `T.own`") || !strings.Contains(request, "a finding of the reviewer") {
		t.Errorf("the pull request's comment does not list all it asks:\n%s", request)
	}
	r.Asked = r.Asked[:1]
	for _, in := range handOff(r, t.TempDir()) {
		if m, _ := in.Value.(map[string]any); in.Kind == "comment" && m["issue"] == 3 && strings.Contains(m["body"].(string), "merge's red") {
			t.Errorf("no merge red asked, the issue's comment still says one:\n%s", m["body"])
		}
	}
}
