package tester

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// A red test's failing line is what its report says of it, a runner's
// framing left out (gotestsum's `=== RUN`, `--- FAIL`), before the run's
// output; with nothing said there, the output's end, marked so.
func TestFailingLineReadsTheReportFirst(t *testing.T) {
	file := filepath.Join(t.TempDir(), "junit.xml")
	report := `<testsuites><testsuite name="pkg">` +
		`<testcase classname="pkg" name="TestMul"><failure message="Failed">=== RUN   TestMul
    mul_test.go:9: got 5, want 6
--- FAIL: TestMul (0.00s)
</failure></testcase>` +
		`<testcase classname="pkg" name="TestQuiet"><failure/></testcase>` +
		`</testsuite></testsuites>`
	if err := os.WriteFile(file, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	r := ran{results: map[string]result{}, suite: map[string]string{}, faults: map[string]string{}}
	if err := readReport(file, r.results, r.suite, nil, nil, r.faults); err != nil {
		t.Fatal(err)
	}
	got := failingLine(r, "pkg.TestMul", "unrelated output", "")
	if got != "Failed / mul_test.go:9: got 5, want 6" {
		t.Errorf("failing line = %q", got)
	}
	got = failingLine(r, "pkg.TestQuiet", "setup\ncurl: (22) The requested URL returned error: 404\n", "")
	if !strings.HasPrefix(got, "setup / curl: (22) The requested URL returned error: 404") || !strings.Contains(got, "the run's output") {
		t.Errorf("failing line = %q, want the output's end, said so", got)
	}
}

// With no agent to judge it, a test red when it ran opens the Draft as
// before: the proof passes, its failing line said, no person asked.
func TestRedAtRunTimeWithNoAgentOpensAsBefore(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_fetch.sh",
		"echo 'curl: (22) The requested URL returned error: 404' >&2\nexit 22\n")
	t.Setenv("WORKLINE_AI", "none")
	v, tests, _, asked, err := proveJudged(runDir, repo, base, patches, s)
	if err != nil || asked {
		t.Fatalf("asked %v, err %v", asked, err)
	}
	if v.Status != verdict.Pass || len(tests) != 1 {
		t.Fatalf("proof = %+v, tests %q: want a pass, as before", v, tests)
	}
	if text := findingsText(v); !strings.Contains(text, "red-read: tests.test_fetch fails on the base on: curl: (22)") {
		t.Errorf("findings %q do not say the failing line", text)
	}
}

// A red by its own assertion is read by the judge too, with an agent
// on: no word list tells a Then from a setup (#2482).
func TestRedByItsAssertionJudgedToo(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_mul.sh",
		". ./lib.sh\ngot=$(mul 2 3)\n[ \"$got\" = 6 ] || { echo \"FAIL mul 2 3: got $got, want 6\" >&2; exit 1; }\n")
	_, _, _, asked, err := proveJudged(runDir, repo, base, patches, s)
	if err != nil || !asked {
		t.Fatalf("asked %v, err %v: want the judge asked", asked, err)
	}
	q, err := os.ReadFile(filepath.Join(runDir, "out", "judge", redProof, "question.yaml"))
	if err != nil || !strings.Contains(string(q), "got 5, want 6") {
		t.Errorf("the question does not quote the failing line (%v):\n%s", err, q)
	}
}

// The judge of a test red when it ran is asked of its failing line, not
// of a build.
func TestRedAtRunTimeAsksOfTheFailingLine(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_fetch.sh",
		"echo 'curl: (22) The requested URL returned error: 404' >&2\nexit 22\n")
	_, _, _, asked, err := proveJudged(runDir, repo, base, patches, s)
	if err != nil || !asked {
		t.Fatalf("asked %v, err %v: want the judge asked", asked, err)
	}
	q, err := os.ReadFile(filepath.Join(runDir, "out", "judge", redProof, "question.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{ranQuestion[:40], "The requested URL returned error: 404", "quoting the failing line"} {
		if !strings.Contains(string(q), want) {
			t.Errorf("the question does not hold %q:\n%s", want, q)
		}
	}
	if strings.Contains(string(q), "Their build broke there") {
		t.Errorf("the question asks of a build:\n%s", q)
	}
}

// A test its report says nothing of takes its line from the run's
// output's end: a line another test printed earlier is not quoted.
func TestFailingLineFromTheOutputTakesItsEnd(t *testing.T) {
	output := "TestFetch: curl: (22) The requested URL returned error: 404\nok 1\nok 2\nmul 2 3: got 5, want 6\n"
	got := failingLine(ran{faults: map[string]string{}}, "pkg.TestMul", output, "")
	if strings.Contains(got, "404") {
		t.Errorf("failing line = %q: want the output's end, no line of another test", got)
	}
}
