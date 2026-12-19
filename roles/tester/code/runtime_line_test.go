package tester

import (
	"fmt"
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

// A test its report says nothing of is quoted what the run said beside
// the base's run, its end: the base's lines, a count aside, are left
// out; what is left is the whole run's, maybe another test's, and said
// to be the run's output, never its own words.
func TestFailingLineFromTheOutputTakesItsEnd(t *testing.T) {
	before := "TestAdd: ok\nok 1\n"
	output := "TestFetch: curl: (22) The requested URL returned error: 404\nok 1\nok 2\nmul 2 3: got 5, want 6\n"
	got := failingLine(ran{faults: map[string]string{}}, "pkg.TestMul", output, before)
	if want := "TestFetch: curl: (22) The requested URL returned error: 404 / mul 2 3: got 5, want 6 (the run's output: its report says nothing of it)"; got != want {
		t.Errorf("failing line = %q, want %q", got, want)
	}
	var many strings.Builder
	for i := range 30 {
		fmt.Fprintf(&many, "gen: part %c failed\n", 'A'+i)
	}
	got = failingLine(ran{faults: map[string]string{}}, "pkg.TestMul", many.String()+"mul 2 3: got 5, want 6\n", before)
	if !strings.HasPrefix(got, fmt.Sprintf("(%d lines above) ", 31-toldLines)) || !strings.Contains(got, "/ mul 2 3: got 5, want 6 (the run's output") || strings.Contains(got, "part A ") {
		t.Errorf("failing line = %q: want the run's last %d new lines, how many above said", got, toldLines)
	}
}

// A test red by an error whose report's text is long, a stack trace,
// is quoted its first lines, then what the run said beside the base's:
// the new line is never cut away by the trace.
func TestFailingLineOfALongErrorShowsWhatIsNew(t *testing.T) {
	var trace strings.Builder
	trace.WriteString("java.lang.IllegalStateException: boom\n")
	for i := range 25 {
		fmt.Fprintf(&trace, "\tat com.x.Calc.frame%d(Calc.java:%d)\n", i, i)
	}
	r := ran{faults: map[string]string{"x.CalcTest.mul": trace.String()}, erred: map[string]string{"x.CalcTest.mul": ""}}
	got := failingLine(r, "x.CalcTest.mul", "base\nnew line of why\n", "base\n")
	if want := "java.lang.IllegalStateException: boom / at com.x.Calc.frame0(Calc.java:0) / at com.x.Calc.frame1(Calc.java:1) / new line of why"; got != want {
		t.Errorf("failing line = %q, want %q", got, want)
	}
}
