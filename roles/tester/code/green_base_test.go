package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

const (
	greenAddLib = "add() { echo $(($1 + $2)); }\n"
	greenMulLib = greenAddLib + "mul() { echo $(($1 * $2)); }\n"
	greenMulSh  = ". ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"
	// A test gated by an environment variable: it exits 77, a skip, without it.
	greenGatedSh = "[ -n \"$WORKLINE_GATED_TESTS\" ] || exit 77\n. ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n"
	// skipAwareCommand runs app/test_*.sh, each a test, to a JUnit report:
	// exit 0 passes, exit 77 is skipped, any other exit fails.
	skipAwareCommand = `f=0; { echo '<testsuite name="app">'; for t in app/test_*.sh; do n=$(basename "$t" .sh); sh "$t" >/dev/null 2>&1; case $? in ` +
		`0) echo "<testcase classname=\"app\" name=\"$n\"/>";; ` +
		`77) echo "<testcase classname=\"app\" name=\"$n\"><skipped/></testcase>";; ` +
		`*) f=1; echo "<testcase classname=\"app\" name=\"$n\"><failure/></testcase>";; esac; done; echo '</testsuite>'; } > {report}; exit $f`
)

// greenRan is what the green proof of a pull request said.
type greenRan struct {
	v            *verdict.Verdict
	stderr       string
	stale, merge string // the record's base, and the merge base of main and the head
}

// greenProof runs the tester's green proof on a pull request, as the
// guard runs it on a fake forge. main holds app/test_old.sh (the record's
// base), then moves on with the merged files (the merge base the branch
// forks from); the branch adds onBranch. The record, written on the first
// commit of main, freezes each file of frozen.
func greenProof(t *testing.T, merged, onBranch map[string]string, frozen ...string) greenRan {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks and settings stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_JUDGED", "")
	t.Setenv("WORKLINE_AI", "none")
	t.Setenv("WORKLINE_GATED_TESTS", "")
	for _, v := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(v+"_NAME", "T")
		t.Setenv(v+"_EMAIL", "t@example.invalid")
	}
	repo, git := gitRepo(t, map[string]string{"lib.sh": greenAddLib})
	write := func(files map[string]string) {
		t.Helper()
		for name, text := range files {
			p := filepath.Join(repo, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	commit := func(msg string) {
		t.Helper()
		git(repo, "add", ".")
		git(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", msg)
	}
	write(map[string]string{"app/test_old.sh": ". ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n"})
	commit("base: a library and its test")
	stale := git(repo, "rev-parse", "HEAD")
	write(merged)
	commit("main moves on")
	merge := git(repo, "rev-parse", "HEAD")
	git(repo, "checkout", "-q", "-b", "change")
	write(onBranch)
	commit("change")
	origin := t.TempDir()
	git(origin, "init", "-q", "--bare")
	git(repo, "remote", "add", "origin", origin)
	git(repo, "push", "-q", "origin", "main", "change")

	rec := draftRecord{Issue: 3, Base: stale, Files: map[string]string{}}
	for _, f := range frozen {
		rec.Files[f] = git(repo, "rev-parse", "HEAD:"+f)
		rec.Tests = append(rec.Tests, "app."+strings.TrimSuffix(filepath.Base(f), ".sh"))
	}
	data, err := json.Marshal(forge.FakeState{
		MergeRequests: []forge.FakeItem{{ID: 41, Branch: testmark.TestsBranch + "3", Base: "main", Labels: []string{},
			Comments: []forge.FakeComment{{Body: rec.body() + "\n" + forge.Marker("sticky=tester/"+testmark.DraftRecordKey), Author: "workline-bot"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(state, data, 0o644); err != nil {
		t.Fatal(err)
	}
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settings, err := json.Marshal(map[string]any{"test-command": skipAwareCommand, "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), settings, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_EVENT", "merge-request")
	t.Setenv("WORKLINE_TARGET", "merge-request:41")
	t.Setenv("WORKLINE_FORGE", "fake:"+state)

	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = errFile
	code := Pre(runDir, repo)
	os.Stderr = orig
	if err := errFile.Close(); err != nil {
		t.Fatal(err)
	}
	said, _ := os.ReadFile(errFile.Name())
	if code != exitNothing {
		t.Fatalf("Pre = %d, want %d (the proof's verdict final); stderr:\n%s", code, exitNothing, said)
	}
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		t.Fatalf("no verdict: %v; stderr:\n%s", err, said)
	}
	return greenRan{v: v, stderr: string(said), stale: stale, merge: merge}
}

// Skipped on both
// Given a pull request whose new test calls a skip on both the base and
// the head (a test gated by an environment variable), When the tester's
// green proof runs, Then no test-red-on-head finding is raised for it.
func TestGreenSkippedOnBothIsNotRed(t *testing.T) {
	g := greenProof(t,
		map[string]string{"app/test_gated.sh": greenGatedSh},
		map[string]string{"lib.sh": greenMulLib},
		"app/test_gated.sh")
	for _, f := range g.v.Findings {
		if f.Rule == "test-red-on-head" {
			t.Errorf("finding %s at %s: %s; want none for a test skipped on the base and on the head (summary %q)", f.Rule, f.Where, f.Message, g.v.Summary)
		}
	}
}

// Stale record
// Given a tester record whose base is an older commit of main than
// today's merge base, When the green proof runs, Then stderr names the
// merge base of main and the head, not the record's commit.
func TestGreenNamesTheMergeBaseOfMain(t *testing.T) {
	// The run's phase line, which names the base, is printed in CI only
	// (#1197): set here, not left to the machine the test runs on.
	t.Setenv("GITHUB_ACTIONS", "true")
	g := greenProof(t,
		map[string]string{},
		map[string]string{"lib.sh": greenMulLib, "app/test_mul.sh": greenMulSh},
		"app/test_mul.sh")
	if g.stale == g.merge {
		t.Fatalf("the record's base and the merge base are the same commit %s", g.stale)
	}
	if !strings.Contains(g.stderr, wording.Short(g.merge)) {
		t.Errorf("stderr does not name the merge base of main and the head, %s:\n%s", wording.Short(g.merge), g.stderr)
	}
	if strings.Contains(g.stderr, wording.Short(g.stale)) {
		t.Errorf("stderr names the record's commit %s, not the merge base %s:\n%s", wording.Short(g.stale), wording.Short(g.merge), g.stderr)
	}
}

// Failing test
// Given a new test that fails on the head, When the green proof runs,
// Then test-red-on-head is still raised.
func TestGreenFailingTestStillRed(t *testing.T) {
	g := greenProof(t,
		map[string]string{},
		map[string]string{"app/test_fail.sh": greenMulSh},
		"app/test_fail.sh")
	found := false
	for _, f := range g.v.Findings {
		if f.Rule == "test-red-on-head" && f.Where == "app.test_fail" {
			found = true
		}
	}
	if !found {
		t.Errorf("no test-red-on-head at app.test_fail: %s %q %+v", g.v.Status, g.v.Summary, g.v.Findings)
	}
	if g.v.Status != verdict.Block {
		t.Errorf("status = %s, want %s", g.v.Status, verdict.Block)
	}
}
