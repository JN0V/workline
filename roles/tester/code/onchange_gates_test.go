package tester

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/runner/contract"
)

const (
	gateAddLib = "add() { echo $(($1 + $2)); }\n"
	gateMulLib = gateAddLib + "mul() { echo $(($1 * $2)); }\n"
	// A test of the tester's gated by an environment variable: it exits
	// 77, a skip, without it; with it, it checks mul.
	gateGatedSh = "[ -n \"$WORKLINE_GATED_TESTS\" ] || exit 77\n. ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"
	// A test of the tester's that runs always.
	gatePlainSh = ". ./lib.sh\n[ \"$(add 1 1)\" = 2 ]\n"
	// gateCommand runs test_*.sh at the root, each a test of the suite t:
	// exit 0 passes, exit 77 is skipped, any other exit fails.
	gateCommand = `f=0; { echo '<testsuite name="t">'; for t in test_*.sh; do n=$(basename "$t" .sh); sh "$t" >/dev/null 2>&1; case $? in ` +
		`0) echo "<testcase classname=\"t\" name=\"$n\"/>";; ` +
		`77) echo "<testcase classname=\"t\" name=\"$n\"><skipped/></testcase>";; ` +
		`*) f=1; echo "<testcase classname=\"t\" name=\"$n\"><failure/></testcase>";; esac; done; echo '</testsuite>'; } > {report}; exit $f`
)

// gateProof is the developer's proof of patches laid on a commit that
// holds the tester's tests: lib.sh with add alone, a gated test of mul,
// a plain test of add. The tester's settings declare the gate
// WORKLINE_GATED_TESTS; the machine's own value of it is cleared.
func gateProof(t *testing.T, patches ...map[string]any) contract.TestOutcome {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks and settings stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("WORKLINE_GATED_TESTS", "")
	repo, _ := gitRepo(t, map[string]string{
		"lib.sh":         gateAddLib,
		"test_gated.sh":  gateGatedSh,
		"test_plain.sh":  gatePlainSh,
	})
	var in []intent.Intention
	for _, p := range patches {
		in = append(in, intent.Intention{Kind: "patch", Value: p})
	}
	ts, err := settingsFor(map[string]any{
		"test-command": gateCommand,
		"test-report":  "junit.xml",
		"test-gates":   []string{"WORKLINE_GATED_TESTS"},
	})
	if err != nil {
		t.Fatal(err)
	}
	o, f := onChangeFor(repo, "HEAD", in, ts, time.Time{}, contract.TestScope{})
	if f != nil {
		t.Fatalf("the proof did not run: %s %s: %s", f.Rule, f.Where, f.Message)
	}
	return o
}

// Tester's gate honoured
// Given a new acceptance test the tester gated behind an environment
// variable, When the proof runs on a change that makes it pass, Then the
// proof runs it with its gate set and counts it green.
func TestOnChangeRunsTheTestersGateAndCountsItGreen(t *testing.T) {
	o := gateProof(t, map[string]any{"file": "lib.sh", "content": gateMulLib})
	if !slices.Contains(o.Passed, "t.test_gated") {
		t.Errorf("Passed = %v, want t.test_gated run with its gate set and passed (Red %v)", o.Passed, o.Red)
	}
	if len(o.Red) != 0 || !o.Green() {
		t.Errorf("Red = %v, Exit = %q; want the proof green", o.Red, o.Exit)
	}
}

// Gate still proves
// Given the same gated test failing on the change, When the proof runs,
// Then it is red: it ran with its gate set and failed, not skipped.
func TestOnChangeGatedTestFailingIsRed(t *testing.T) {
	o := gateProof(t, map[string]any{"file": "lib.sh", "content": gateAddLib + "mul() { echo 7; }\n"})
	if !slices.Contains(o.Red, "t.test_gated") {
		t.Errorf("Red = %v, want t.test_gated red", o.Red)
	}
	if o.Exit == "" {
		t.Errorf("Exit is empty: the gated test was skipped, not run with its gate set and failed (Red %v, Passed %v)", o.Red, o.Passed)
	}
	if o.Green() {
		t.Error("the proof is green, want red")
	}
}

// Developer's skip stays red
// Given a developer commit that adds a skip to a tester's test, When the
// proof runs, Then that test is red, as today: the declared gate
// unlocks nothing there, the skip is unconditional.
func TestOnChangeDeveloperSkipStaysRed(t *testing.T) {
	o := gateProof(t,
		map[string]any{"file": "lib.sh", "content": gateMulLib},
		map[string]any{"file": "test_plain.sh", "content": "exit 77\n" + gatePlainSh})
	if !slices.Contains(o.Red, "t.test_plain") {
		t.Errorf("Red = %v, want t.test_plain red: a skip a developer added", o.Red)
	}
	if slices.Contains(o.Passed, "t.test_plain") {
		t.Errorf("Passed = %v holds t.test_plain, skipped by the change", o.Passed)
	}
}
