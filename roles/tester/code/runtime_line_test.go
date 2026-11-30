package tester

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/verdict"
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
	got, setup := failingLine(r, "pkg.TestMul", "unrelated output")
	if got != "Failed / mul_test.go:9: got 5, want 6" || setup != "" {
		t.Errorf("failing line = %q, setup %q", got, setup)
	}
	got, setup = failingLine(r, "pkg.TestQuiet", "setup\ncurl: (22) The requested URL returned error: 404\n")
	if !strings.HasPrefix(got, "setup / curl: (22) The requested URL returned error: 404") || !strings.Contains(got, "the run's output") {
		t.Errorf("failing line = %q, want the output's end, said so", got)
	}
	if setup != "curl: (22) The requested URL returned error: 404" {
		t.Errorf("setup = %q, want the 404 line", setup)
	}
}

// A setup line deep in a report's text, past the lines quoted, still
// opens the quote.
func TestFailingLineQuotesASetupSignFirst(t *testing.T) {
	r := ran{faults: map[string]string{"pkg.TestFetch": "step 1\nstep 2\nstep 3\nstep 4\nfetch: HTTP 404 Not Found\n"}}
	got, setup := failingLine(r, "pkg.TestFetch", "")
	if setup != "fetch: HTTP 404 Not Found" || !strings.HasPrefix(got, "fetch: HTTP 404 Not Found / step 1") {
		t.Errorf("failing line = %q, setup %q", got, setup)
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

// A red by its own assertion, no sign of a setup failure in its line, is
// red as before with an agent on: the judge is not asked, the line said.
func TestRedByItsAssertionNotJudged(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_mul.sh",
		". ./lib.sh\ngot=$(mul 2 3)\n[ \"$got\" = 6 ] || { echo \"FAIL mul 2 3: got $got, want 6\" >&2; exit 1; }\n")
	v, tests, _, asked, err := proveJudged(runDir, repo, base, patches, s)
	if err != nil || asked {
		t.Fatalf("asked %v, err %v: want no judge", asked, err)
	}
	if v.Status != verdict.Pass || len(tests) != 1 || !strings.Contains(findingsText(v), "got 5, want 6") {
		t.Fatalf("proof = %+v, tests %q", v, tests)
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

// A test its report says nothing of takes its line from the run's output,
// shared by every test: a 404 another test printed before the output's
// end is not this test's setup sign (#2482, review round 2).
func TestFailingLineFromTheOutputTakesNoSignOfAnotherTest(t *testing.T) {
	output := "TestFetch: curl: (22) The requested URL returned error: 404\nok 1\nok 2\nmul 2 3: got 5, want 6\n"
	got, setup := failingLine(ran{faults: map[string]string{}}, "pkg.TestMul", output)
	if setup != "" || strings.Contains(got, "404") {
		t.Errorf("failing line = %q, setup %q: want the output's end, no sign of another test", got, setup)
	}
}
