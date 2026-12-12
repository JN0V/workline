package tester

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

const (
	symptomDraftID     = 41
	symptomDraftBranch = testmark.TestsBranch + "3"
	symptomMulTest     = ". ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"
)

// symptomWorld is a bug's parent, #3, closed in its parts: a clone with an
// origin, the tester's Draft of #3 open on the fake forge, its one test
// file, app/test_mul.sh, on the Draft's branch only, and main as main is:
// "fixed" has the code the test needs, "red" lacks it, "clash" holds a
// file of that name the Draft's does not merge over. It gives the clone,
// the origin, the forge, the settings and the forge's state file.
func symptomWorld(t *testing.T, main string) (repo, origin string, f *forge.Fake, s Settings, state string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks and settings stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_EVENT", "")
	t.Setenv("WORKLINE_JUDGED", "")
	for _, v := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(v+"_NAME", "T")
		t.Setenv(v+"_EMAIL", "t@example.invalid")
	}
	repo, git := gitRepo(t, map[string]string{"lib.sh": "add() { echo $(($1 + $2)); }\n"})
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(msg string) {
		git(repo, "add", ".")
		git(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", msg)
	}
	write("app/test_old.sh", ". ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n")
	commit("base: a library and its test")
	base := git(repo, "rev-parse", "HEAD")
	git(repo, "checkout", "-q", "-b", symptomDraftBranch)
	write("app/test_mul.sh", symptomMulTest)
	commit("test: multiply")
	blob := git(repo, "rev-parse", "HEAD:app/test_mul.sh")
	git(repo, "checkout", "-q", "main")
	switch main {
	case "fixed":
		write("lib.sh", "add() { echo $(($1 + $2)); }\nmul() { echo $(($1 * $2)); }\n")
		commit("fix: mul")
	case "clash":
		write("app/test_mul.sh", "other\n")
		commit("test: another mul test")
	}
	origin = t.TempDir()
	git(origin, "init", "-q", "--bare")
	git(repo, "remote", "add", "origin", origin)
	git(repo, "push", "-q", "origin", "main", symptomDraftBranch)

	rec := draftRecord{Issue: 3, Base: base, Files: map[string]string{"app/test_mul.sh": blob}, Tests: []string{"app.test_mul"}}
	data, err := json.Marshal(forge.FakeState{
		Issues: []forge.FakeItem{{ID: 3, Title: "Multiply", Body: "x", Labels: []string{"bug"}, Author: "ann", Insider: true}},
		MergeRequests: []forge.FakeItem{{ID: symptomDraftID, Branch: symptomDraftBranch, Base: "main", Draft: true, Labels: []string{},
			Comments: []forge.FakeComment{{Body: rec.body() + "\n" + forge.Marker("sticky=tester/"+testmark.DraftRecordKey), Author: "workline-bot"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	state = filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = SettingsFrom(map[string]any{"test-command": gradleLike("1"), "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	return repo, origin, &forge.Fake{Path: state, Repo: repo}, s, state
}

// otherMRs are the forge's merge requests but the tester's Draft of #3.
func otherMRs(t *testing.T, state string) []forge.FakeItem {
	t.Helper()
	data, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var st forge.FakeState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	var out []forge.FakeItem
	for _, m := range st.MergeRequests {
		if m.ID != symptomDraftID {
			out = append(out, m)
		}
	}
	return out
}

// Green is kept
// Given a bug's parent closed because its reproduction tests are green on
// main, When the line next runs, Then those tests reach main through one
// merge request, as any test does, and the parent names it.
func TestSymptomGreenOpensOneMergeRequestForItsTests(t *testing.T) {
	repo, origin, f, s, state := symptomWorld(t, "fixed")
	git := func(dir string, args ...string) string { _, run := gitRepo(t, nil); return run(dir, args...) }
	mainBefore := git(origin, "rev-parse", "refs/heads/main")

	sym, err := proveSymptom(repo, f, 3, []int{6}, s)
	if err != nil || !sym.Green {
		t.Fatalf("proveSymptom = green %v, %v (%s); want green", sym.Green, err, sym.Why)
	}
	mrs := otherMRs(t, state)
	if len(mrs) != 1 {
		t.Fatalf("%d merge requests besides the Draft, want the tests' one: %+v", len(mrs), mrs)
	}
	mr := mrs[0]
	if mr.Closed || mr.Base != "main" || mr.Branch == "" || mr.Branch == symptomDraftBranch {
		t.Errorf("the tests' merge request = %+v, want one open onto main from a branch of its own", mr)
	}
	if got := git(origin, "show", "refs/heads/"+mr.Branch+":app/test_mul.sh"); got != strings.TrimSpace(symptomMulTest) {
		t.Errorf("the tests' branch holds app/test_mul.sh = %q, want the Draft's", got)
	}
	if got := git(origin, "rev-parse", "refs/heads/main"); got != mainBefore {
		t.Errorf("main on the origin moved to %s: the tests reach it by the merge request, never a push", got)
	}
	if body := sym.Body(); !strings.Contains(body, fmt.Sprintf("#%d", mr.ID)) && !strings.Contains(body, fmt.Sprintf("!%d", mr.ID)) {
		t.Errorf("the parent's comment does not name merge request %d:\n%s", mr.ID, body)
	}
}

// Run twice
// Given that merge request already open or merged, When the tester runs
// again, Then no second merge request is opened for the same tests, nor
// is its branch pushed over.
func TestSymptomRunTwiceOpensNoSecondMergeRequest(t *testing.T) {
	repo, origin, f, s, state := symptomWorld(t, "fixed")
	git := func(dir string, args ...string) string { _, run := gitRepo(t, nil); return run(dir, args...) }
	if sym, err := proveSymptom(repo, f, 3, []int{6}, s); err != nil || !sym.Green {
		t.Fatalf("first run = green %v, %v (%s)", sym.Green, err, sym.Why)
	}
	first := otherMRs(t, state)
	if len(first) != 1 {
		t.Fatalf("first run: %d merge requests besides the Draft, want 1", len(first))
	}
	tip := git(origin, "rev-parse", "refs/heads/"+first[0].Branch)

	// Open still.
	if sym, err := proveSymptom(repo, f, 3, []int{6}, s); err != nil || !sym.Green {
		t.Fatalf("second run = green %v, %v (%s)", sym.Green, err, sym.Why)
	}
	if again := otherMRs(t, state); len(again) != 1 || again[0].ID != first[0].ID {
		t.Errorf("second run, the merge request open: %+v, want only #%d", again, first[0].ID)
	}
	if got := git(origin, "rev-parse", "refs/heads/"+first[0].Branch); got != tip {
		t.Errorf("the tests' branch was pushed over an open merge request: %s, was %s", got, tip)
	}

	// Merged since: the forge lists it no more as open.
	data, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var st forge.FakeState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	for i := range st.MergeRequests {
		if m := &st.MergeRequests[i]; m.ID == first[0].ID {
			m.Closed, m.Merged, m.MergedAs = true, true, "main"
			m.MergedAt = time.Now().UTC().Format(time.RFC3339)
		}
	}
	if data, err = json.Marshal(st); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if sym, err := proveSymptom(repo, f, 3, []int{6}, s); err != nil {
		t.Fatalf("third run: %v (%s)", err, sym.Why)
	}
	if after := otherMRs(t, state); len(after) != 1 {
		t.Errorf("third run, the merge request merged: %d merge requests besides the Draft, want the one: %+v", len(after), after)
	}
}

// Not proven, not merged
// Given a bug's parent whose reproduction tests are red, or do not merge
// over main, When the line runs, Then nothing is merged, no branch is
// pushed and no merge request opened, and the proof says it is not green:
// the closing stays a person's, as today.
func TestSymptomNotProvenMergesNothing(t *testing.T) {
	for _, main := range []string{"red", "clash"} {
		t.Run(main, func(t *testing.T) {
			repo, origin, f, s, state := symptomWorld(t, main)
			git := func(dir string, args ...string) string { _, run := gitRepo(t, nil); return run(dir, args...) }
			sym, err := proveSymptom(repo, f, 3, []int{6}, s)
			if err != nil {
				t.Fatal(err)
			}
			if sym.Green || sym.Why == "" {
				t.Errorf("symptom = green %v, why %q; want not green, with its reason", sym.Green, sym.Why)
			}
			if mrs := otherMRs(t, state); len(mrs) != 0 {
				t.Errorf("a merge request was opened for tests not proven: %+v", mrs)
			}
			if got := git(origin, "branch", "--format=%(refname:short)"); got != "main\n"+symptomDraftBranch {
				t.Errorf("branches on the origin = %q, want main and the Draft's alone", got)
			}
		})
	}
}
