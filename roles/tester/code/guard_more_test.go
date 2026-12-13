package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/worktext"
)

// guardPost runs the tester's post on the scenarios of an issue adding
// mul beside add, kept as today, with the agent's intentions.
func guardPost(t *testing.T, intents []intent.Intention, labels ...string) (code int, runDir string) {
	t.Helper()
	repo, base := guardBase(t)
	runDir = t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settings, err := json.Marshal(map[string]any{"test-command": gradleLike("1"), "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), settings, 0o644); err != nil {
		t.Fatal(err)
	}
	issue := task{Issue: 7, Title: "Multiply", Base: base, Labels: labels, Text: "Add a multiplication; addition stays as it is.", Scenarios: []worktext.Scenario{
		{Name: "Multiply two numbers", Text: "Given 2 and 3, When mul is called, Then it gives 6."},
		{Name: "Addition kept", Text: "Given 2 and 3, When add is called, Then it gives 5, as today."},
	}}
	data, err := json.Marshal(issue)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", taskFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		t.Fatal(err)
	}
	return Post(runDir, repo), runDir
}

var (
	addGuard = intent.Intention{Kind: "patch", Value: map[string]any{"file": "app/test_add.sh", "content": ". ./lib.sh\n[ \"$(add 2 3)\" = 5 ]\n"}}
	kept     = intent.Intention{Kind: "covers", Value: map[string]any{"scenario": "Addition kept", "tests": []any{"app.test_add"}, "reason": "kept as today"}}
)

// Guards alone: given only a guard test, its other scenario given a
// reason, and the tester's note that the base already does it, when the
// tests are proven on the base, then no Draft opens, nothing red, and
// the product owner is asked whether the issue is already true today,
// the tester's words and its guard said: never handed on as passed,
// never blocked. With no such note, the product owner is not asked: the
// engine never says it for the tester.
func TestGuardsAloneAskTheProductOwner(t *testing.T) {
	reason := intent.Intention{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "reason": "a person reads it"}}
	code, runDir := guardPost(t, []intent.Intention{addGuard, reason, kept})
	if out, _ := os.ReadFile(filepath.Join(runDir, "out", "intentions.yaml")); strings.Contains(string(out), "Already true today?") {
		t.Errorf("Post = %d, the product owner asked with no note of the tester's:\n%s", code, out)
	}
	code, runDir = guardPost(t, []intent.Intention{addGuard, reason, kept,
		{Kind: "note", Value: "mul is already there: the base multiplies."}})
	said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
	out, _ := os.ReadFile(filepath.Join(runDir, "out", "intentions.yaml"))
	for _, want := range []string{"Already true today? The tester says:", "a person reads it", "app.test_add", "workline:to-refine"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("Post = %d, the product owner not asked with %q:\n%s\n%s", code, want, said, out)
		}
	}
	if code != 0 || !strings.Contains(string(said), "already-true-asked") {
		t.Errorf("Post = %d:\n%s", code, said)
	}
	if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err == nil {
		t.Error("a Draft opened with a guard alone")
	}
}

// A bug not shown: given a bug whose test of its scenario passes on the
// base, beside a guard, when the tests are proven, then it is not
// reproduced, as with no guard: marked needs-repro, no Draft.
func TestBugGreenBesideAGuardIsNotReproduced(t *testing.T) {
	greenMul := intent.Intention{Kind: "patch", Value: map[string]any{"file": "app/test_mul.sh", "content": ". ./lib.sh\n[ \"$(add 3 3)\" = 6 ]\n"}}
	_, runDir := guardPost(t, []intent.Intention{greenMul, addGuard,
		{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "tests": []any{"app.test_mul"}}}, kept}, "bug")
	out, _ := os.ReadFile(filepath.Join(runDir, "out", "intentions.yaml"))
	if !strings.Contains(string(out), "workline:needs-repro") {
		t.Errorf("a bug with no red test beside its guard is not marked not reproduced:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(runDir, "out", "merge-request.yaml")); err == nil {
		t.Error("a Draft opened for a bug not shown")
	}
}

// A guard shared: given the one test green on the base declared both for
// the scenario the change alters and as the guard of the kept one, when
// the tests are proven beside a red one, then it proves nothing of the
// changed scenario: said green on the base, listed unproven, the red one
// kept in the Draft (#2872).
func TestGuardSharedWithAChangedScenarioIsListedGreen(t *testing.T) {
	mul := intent.Intention{Kind: "patch", Value: map[string]any{"file": "app/test_mul.sh", "content": ". ./lib.sh\n[ \"$(mul 2 3)\" = 6 ]\n"}}
	_, runDir := guardPost(t, []intent.Intention{mul, addGuard,
		{Kind: "covers", Value: map[string]any{"scenario": "Multiply two numbers", "tests": []any{"app.test_mul", "app.test_add"}}}, kept})
	said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
	for _, want := range []string{"test-green-on-base", "app.test_add", "listed unproven"} {
		if !strings.Contains(string(said), want) {
			t.Errorf("a green test declared for a changed scenario not said green, %q missing:\n%s", want, said)
		}
	}
	mr, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml"))
	if err != nil {
		t.Fatalf("no Draft for the red test beside the green one: %v\n%s", err, said)
	}
	if !strings.Contains(string(mr), "Guards**, kept as today") || strings.Contains(string(mr), "Addition kept: its tests pass") {
		t.Errorf("the kept scenario's guard, green as it must be, not said a guard:\n%s", mr)
	}
}
