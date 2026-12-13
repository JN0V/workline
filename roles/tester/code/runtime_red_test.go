package tester

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
)

// shellSuite runs each test_*.sh of the root, each a test, to a JUnit
// report; a test's own output (its stderr) is the command's output.
const shellSuite = `f=0; { echo '<testsuite name="tests">'; for t in test_*.sh; do n=$(basename "$t" .sh); ` +
	`if sh "$t" >&2; then echo "<testcase classname=\"tests\" name=\"$n\"/>"; ` +
	`else f=1; echo "<testcase classname=\"tests\" name=\"$n\"><failure/></testcase>"; fi; done; echo '</testsuite>'; } > {report}; exit $f`

// runtimeRed is a repository whose base holds a library (its mul adds,
// wrongly) and one passing test, and the settings and patch of a tester
// whose one new test, name, holds script. It builds: it is red by what it
// says when it runs. An agent is on, to judge a doubt.
func runtimeRed(t *testing.T, name, script string) (repo, base, runDir string, s Settings, patches []intent.Intention) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks and settings stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_AI", "claude")
	t.Setenv("WORKLINE_JUDGED", "")
	repo, run := gitRepo(t, map[string]string{
		"lib.sh":      "add() { echo $(($1 + $2)); }\nmul() { echo $(($1 + $2)); }\n",
		"test_old.sh": ". ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n",
	})
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	// No gate and no review on the tests: only the red proof runs.
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte("routing: {events: {merge-request: []}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(repo, "add", ".")
	run(repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "config")
	base = run(repo, "rev-parse", "HEAD")
	s = Settings{
		Command:         shellSuite,
		Report:          "junit.xml",
		Paths:           []string{"test_*.sh", "**/test_*.sh"},
		JudgeReadRounds: 1,
		JudgeReadMax:    10,
		issue:           "Given 2 and 3, When mul is called, Then it returns 6.",
	}
	patches = []intent.Intention{{Kind: "patch", Value: map[string]any{"file": name, "content": script}}}
	runDir = filepath.Join(repo, ".git", "workline", "runs", "20260101T000000-tester")
	return repo, base, runDir, s, patches
}

// provedRed is the red proof as post runs it: when the judge is asked
// (a doubt), it answers as given, and the proof runs again with it.
func provedRed(t *testing.T, runDir, repo, base string, s Settings, patches []intent.Intention, answer string) (*verdict.Verdict, []string) {
	t.Helper()
	v, tests, _, asked, err := proveJudged(runDir, repo, base, patches, s)
	if err != nil {
		t.Fatal(err)
	}
	if !asked {
		return v, tests
	}
	if err := os.WriteFile(filepath.Join(runDir, "out", "judge", redProof, "answer.yaml"), []byte(answer), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_JUDGED", "answered")
	v, tests, _, asked, err = proveJudged(runDir, repo, base, patches, s)
	t.Setenv("WORKLINE_JUDGED", "")
	if err != nil || asked {
		t.Fatalf("answered: asked %v, err %v", asked, err)
	}
	return v, tests
}

// findingsText is every finding of a verdict, its rule and message, on
// one text.
func findingsText(v *verdict.Verdict) string {
	var b strings.Builder
	for _, f := range v.Findings {
		b.WriteString(f.Rule + ": " + f.Message + "\n")
	}
	return b.String()
}

// Setup failure sent back: given a test that fails on the base with a
// 404 from a download before its assertion, when the tester proves it
// red, then the Draft is not opened (the proof is refused), and the
// tester is told, the failing line quoted.
func TestRedByDownloadFailureSentBack(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_fetch.sh",
		"echo 'curl: (22) The requested URL returned error: 404' >&2\nexit 22\n. ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n")
	v, tests := provedRed(t, runDir, repo, base, s, patches,
		"yes: false\nwhy: the test fails on a download's 404, not on its Then\nlevel: model\nmodel: m\n")
	if v == nil || v.Status != verdict.Block {
		t.Fatalf("proof = %+v, want it refused (block): the red is a download's 404", v)
	}
	if len(tests) != 0 {
		t.Errorf("tests = %q, want none proven red", tests)
	}
	if text := findingsText(v); !strings.Contains(text, "The requested URL returned error: 404") {
		t.Errorf("findings %q do not quote the 404 line", text)
	}
}

// Right reason kept: given a test that fails on the base by its own
// assertion on what the scenario says, when the tester proves it red,
// then the Draft opens as today: the proof passes with the test red.
func TestRedByItsAssertionKept(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_mul.sh",
		". ./lib.sh\ngot=$(mul 2 3)\n[ \"$got\" = 6 ] || { echo \"FAIL mul 2 3: got $got, want 6\" >&2; exit 1; }\n")
	v, tests := provedRed(t, runDir, repo, base, s, patches,
		"yes: true\nwhy: the assertion on mul fails, as the scenario says\nlevel: model\nmodel: m\n")
	if v == nil || v.Status != verdict.Pass {
		t.Fatalf("proof = %+v, want a pass: the test is red by its own assertion", v)
	}
	if want := []string{"tests.test_mul"}; !slices.Equal(tests, want) {
		t.Errorf("tests = %q, want %q", tests, want)
	}
}

// Fixture fault sent back: given a fixture that fails a check for a
// reason the scenario does not name (a dead link), when the tester
// proves it red, then it is sent back with that failure quoted.
func TestRedByDeadLinkSentBack(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_links.sh",
		"echo 'link-check: dead link docs/gone.md referenced from README.md' >&2\nexit 1\n. ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n")
	v, tests := provedRed(t, runDir, repo, base, s, patches,
		"yes: false\nwhy: the fixture fails a link check the scenario does not name, not its Then\nlevel: model\nmodel: m\n")
	if v == nil || v.Status != verdict.Block {
		t.Fatalf("proof = %+v, want it refused (block): the red is a dead link", v)
	}
	if len(tests) != 0 {
		t.Errorf("tests = %q, want none proven red", tests)
	}
	if text := findingsText(v); !strings.Contains(text, "dead link docs/gone.md referenced from README.md") {
		t.Errorf("findings %q do not quote the dead link line", text)
	}
}

// Said on the Draft: given a red the tester judged to be for its Then,
// when the Draft opens, then it says, per test, the failing line it read.
func TestDraftSaysTheFailingLinePerTest(t *testing.T) {
	repo, base, runDir, s, patches := runtimeRed(t, "test_mul.sh",
		". ./lib.sh\ngot=$(mul 2 3)\n[ \"$got\" = 6 ] || { echo \"FAIL mul 2 3: got $got, want 6\" >&2; exit 1; }\n")
	v, _ := provedRed(t, runDir, repo, base, s, patches,
		"yes: true\nwhy: the assertion on mul fails, as the scenario says\nlevel: model\nmodel: m\n")
	if v == nil || v.Status != verdict.Pass {
		t.Fatalf("proof = %+v, want a pass: the test is red by its own assertion", v)
	}
	body := draftBody(task{Issue: 3}, nil, nil, nil, nil, nil, nil, v)
	for _, want := range []string{"test_mul", "FAIL mul 2 3: got 5, want 6"} {
		if !strings.Contains(body, want) {
			t.Errorf("the Draft's body does not say %q:\n%s", want, body)
		}
	}
}
