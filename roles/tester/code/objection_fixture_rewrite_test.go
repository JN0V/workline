package tester

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
)

const (
	calcFixture  = "calc/testdata/in.txt"
	calcTestFile = "calc/read_test.sh"
)

// fixtureAnswer is a project whose base holds no test, then a branch
// holding a frozen test file and its fixture, and the objection's answer
// about one of them (the fixture): the checkout, the answer, and the
// settings whose test command reports TestRead red when the text
// `rewritten` is in the test file or the fixture, green otherwise.
func fixtureAnswer(t *testing.T, frozenTest, file string) (string, answer, Settings) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("WORKLINE_AI", "claude")
	t.Setenv("WORKLINE_JUDGED", "")
	repo, run := gitRepo(t, map[string]string{"README.md": "calc\n"})
	commit := func(msg string) {
		run(repo, "add", "-A")
		run(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", msg)
	}
	write := func(name, text string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// No gate and no review on the tests: only the red proof runs.
	write(".workline/config.yaml", "routing: {events: {merge-request: []}}\n")
	commit("config")
	base := run(repo, "rev-parse", "HEAD")
	write(calcTestFile, frozenTest)
	write(calcFixture, "2 3\n")
	commit("tests")
	s := Settings{
		Report: "junit.xml",
		Paths:  []string{"**/*_test.sh"},
		Command: `{ printf '<testsuite name="calc"><testcase classname="calc" name="TestOld"/>'; ` +
			`if [ -f calc/read_test.sh ]; then ` +
			`if cat calc/read_test.sh calc/testdata/in.txt 2>/dev/null | grep -q rewritten; then ` +
			`printf '<testcase classname="calc" name="TestRead"><failure message="want 6"/></testcase>'; ` +
			`else printf '<testcase classname="calc" name="TestRead"/>'; fi; fi; ` +
			`printf '</testsuite>'; } > {report}`,
	}
	rec := draftRecord{Issue: 3, Base: base, Files: map[string]string{
		calcTestFile: run(repo, "rev-parse", "HEAD:"+calcTestFile),
		calcFixture:  run(repo, "rev-parse", "HEAD:"+calcFixture),
	}}
	if file == calcFixture {
		rec.Tests = []string{"calc.TestRead"}
	}
	a := answer{Mode: modeAgent, Issue: 3, Thread: "t1", URL: "https://example.invalid/mr/1", File: file, Kind: "over-specified",
		Scenario: worktext.Scenario{Name: "Read", Text: "Given a calculation, When read, Then it is six."}, Record: rec}
	return repo, a, s
}

// answeredWith gives judgeAnswer the answer a tester gives: one whole
// patch of file, and its reason. It returns the exit code, the verdict
// written, and the run's folder.
func answeredWith(t *testing.T, repo string, a answer, s Settings, content string) (int, *verdict.Verdict, string) {
	t.Helper()
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	intents := []intent.Intention{
		{Kind: "patch", Value: map[string]any{"file": a.File, "content": content}},
		{Kind: "note", Value: "the fixture gave the calculation a sum the scenario does not ask for"},
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		t.Fatal(err)
	}
	code := judgeAnswer(runDir, repo, a, s)
	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		t.Fatalf("no verdict written (exit %d): %v", code, err)
	}
	return code, v, runDir
}

// Fixture proven through its tests
// Given a frozen test that reads a fixture under testdata/,
// When the tester rewrites the fixture alone,
// Then the tests that read it are run on the base with the rewrite, and
// the rewrite is kept: it is not refused as no-new-test, and the test is
// named red.
func TestFixtureRewriteIsProvenThroughItsTests(t *testing.T) {
	repo, a, s := fixtureAnswer(t, "#!/bin/sh\n# TestRead: Given testdata/in.txt, When added, Then six\ncat testdata/in.txt\n", calcFixture)
	t.Setenv("WORKLINE_AI", "none") // no judge of its red line: proven as the run said
	code, v, runDir := answeredWith(t, repo, a, s, "rewritten\n3 3\n")
	for _, f := range v.Findings {
		if f.Rule == "no-new-test" {
			t.Errorf("the fixture's rewrite is refused as no-new-test: %s", f.Message)
		}
	}
	if code != 0 || v.Status != verdict.Pass {
		t.Fatalf("exit %d, verdict %s (%s): %+v; want the rewrite kept", code, v.Status, v.Summary, v.Findings)
	}
	kept, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(kept, func(in intent.Intention) bool {
		return in.Kind == "patch" && slices.Equal(intent.PatchFiles(in.Value), []string{calcFixture})
	}) {
		t.Errorf("the fixture's patch is not kept: %+v", kept)
	}
	said := ""
	for _, name := range []string{"verdict.yaml", "intentions.yaml"} {
		data, err := os.ReadFile(filepath.Join(runDir, "out", name))
		if err != nil {
			t.Fatal(err)
		}
		said += string(data)
	}
	if !strings.Contains(said, "TestRead") {
		t.Errorf("the test red on the rewrite is not named:\n%s", said)
	}
}

// Fixture no test reads
// Given a rewritten fixture that no frozen test names,
// When it is proven,
// Then it is refused, saying `no test reads` the fixture's path.
func TestFixtureRewriteNoTestReadsIsRefused(t *testing.T) {
	repo, a, s := fixtureAnswer(t, "#!/bin/sh\n# TestRead: Given a sum, When added, Then six\ncat other.txt\n", calcFixture)
	code, v, _ := answeredWith(t, repo, a, s, "rewritten\n3 3\n")
	if code != 1 || v.Status != verdict.Block {
		t.Fatalf("exit %d, verdict %s (%s); want the rewrite refused", code, v.Status, v.Summary)
	}
	said := v.Summary
	for _, f := range v.Findings {
		said += "\n" + f.Message
	}
	if want := "no test reads " + calcFixture; !strings.Contains(said, want) {
		t.Errorf("the refusal does not say %q:\n%s", want, said)
	}
}

// Test rewrites as today
// Given a rewrite of a test file that is red on the base,
// When it is proven,
// Then it is judged as today: its new test red, the rewrite kept.
// Kept as today.
func TestTestFileRewriteIsJudgedAsToday(t *testing.T) {
	repo, a, s := fixtureAnswer(t, "#!/bin/sh\n# TestRead: Given testdata/in.txt, When added, Then six\ncat testdata/in.txt\n", calcTestFile)
	t.Setenv("WORKLINE_AI", "none") // no judge of its red line: proven as the run said
	code, v, runDir := answeredWith(t, repo, a, s, "#!/bin/sh\n# rewritten TestRead: Given testdata/in.txt, When added, Then six\ncat testdata/in.txt\n")
	if code != 0 || v.Status != verdict.Pass || !strings.Contains(v.Summary, "rewritten") {
		t.Fatalf("exit %d, verdict %s (%s): %+v; want the test's rewrite kept", code, v.Status, v.Summary, v.Findings)
	}
	kept, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(kept, func(in intent.Intention) bool {
		return in.Kind == "patch" && slices.Equal(intent.PatchFiles(in.Value), []string{calcTestFile})
	}) {
		t.Errorf("the test file's patch is not kept: %+v", kept)
	}
}
