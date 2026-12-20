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
	"go.yaml.in/yaml/v3"
)

// testerGives joins a fixture tester whose test run gives change when the
// patches are laid on the commit, and base when none is (the base run);
// baseNot, when set, is why the base run did not run. Git is cut off from
// the machine's settings.
func testerGives(t *testing.T, change, base contract.TestOutcome, baseNot *verdict.Finding) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("WORKLINE_FORGE", "")
	t.Setenv("WORKLINE_ROLES_DIR", "../..")
	r := contract.NewRegistry()
	r.Join("tester", contract.Role{Tests: &contract.Tests{
		CommandRuns: func(string, string, map[string]any) (string, *verdict.Finding, error) {
			return "fake", nil, nil
		},
		Settings: func(map[string]any) (contract.TestSettings, error) {
			return contract.TestSettings{Command: "fake"}, nil
		},
		OnChange: func(_, rev string, patches []intent.Intention, _ contract.TestSettings, _ time.Time, _ contract.TestScope) (contract.TestOutcome, *verdict.Finding) {
			o := change
			if len(patches) == 0 {
				if baseNot != nil {
					return contract.TestOutcome{}, baseNot
				}
				o = base
			}
			o.At, o.Runs = rev, 1
			return o, nil
		},
	}})
	t.Cleanup(contract.UseForTest(r))
}

const libDiff = "diff --git a/src/lib.go b/src/lib.go\n--- a/src/lib.go\n+++ b/src/lib.go\n@@ -1 +1,2 @@\n package lib\n+var X = 1\n"

// openedPR runs the developer's post on one patch to src/lib.go, in a
// repository holding files beside it, and gives whether the pull request
// it writes is a Draft, and its body.
func openedPR(t *testing.T, files map[string]string) (draft bool, body string) {
	t.Helper()
	files["src/lib.go"] = "package lib\n"
	repo := gitRepo(t, files)
	base := gitIn(t, repo, "rev-parse", "HEAD")
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON("settings.json", map[string]any{})
	writeJSON(pickFile, devmark.Act{Act: "code", Issue: 3, At: base})
	writeJSON(boundsFile, Bounds{Issue: 3, Kind: devmark.KindTask, Scope: []string{"src/lib.go"}})
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{{Kind: "patch", Value: libDiff}}); err != nil {
		t.Fatal(err)
	}
	if code := Post(runDir, repo); code != 0 {
		t.Fatalf("Post exited %d", code)
	}
	data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var mr struct {
		Draft bool   `yaml:"draft"`
		Body  string `yaml:"body"`
	}
	if err := yaml.Unmarshal(data, &mr); err != nil {
		t.Fatal(err)
	}
	return mr.Draft, mr.Body
}

// linesWith are the lines of text holding s.
func linesWith(text, s string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, s) {
			out = append(out, l)
		}
	}
	return out
}

// Base red, no Draft
// Given a test red on the base and on the change,
// When the developer proves its change,
// Then the pull request opens ready, and its proof lists that test as
// red on the base too.
func TestBaseRedOpensReady(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"}, nil)
	draft, body := openedPR(t, map[string]string{})
	if draft {
		t.Errorf("a test red on the base too opened a Draft, want a ready pull request:\n%s", body)
	}
	if l := linesWith(body, "red on the base too"); len(l) == 0 || !strings.Contains(strings.Join(l, "\n"), "T.base") {
		t.Errorf("the proof does not list T.base as red on the base too:\n%s", body)
	}
}

// Its own red, Draft
// Given a test green on the base and red with the change,
// When the developer proves it,
// Then it opens a Draft naming that test, as today.
func TestOwnRedOpensADraft(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.own"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok", "T.own"}}, nil)
	draft, body := openedPR(t, map[string]string{})
	if !draft {
		t.Errorf("a test the change turns red opened ready, want a Draft:\n%s", body)
	}
	if !strings.Contains(body, "T.own") {
		t.Errorf("the Draft does not name T.own:\n%s", body)
	}
}

// A round says its own
// Given a review round whose fix leaves 3 tests red, 1 green on the base,
// When the round is pushed,
// Then its comment names that 1 as its own and the 2 others as red on
// the base.
func TestRoundSortsItsOwnRedFromTheBases(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.a", "T.b", "T.c"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok", "T.c"}, Red: []string{"T.a", "T.b"}, Exit: "exit status 1"}, nil)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(roundFile, round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: devmark.Act{Act: "code", Issue: 3},
		Asked: []devmark.Asked{{Key: "correctness|src/lib.go|wrong", Lens: "correctness", Where: "src/lib.go:1", Holds: "blocks", Text: "wrong"}}})
	writeJSON(boundsFile, Bounds{Issue: 3, Scope: []string{"src/lib.go"}})
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{{Kind: "patch", Value: libDiff}}); err != nil {
		t.Fatal(err)
	}

	if code := reviewPost(runDir, repo, Settings{Rounds: 3}); code != 0 {
		t.Fatalf("reviewPost exited %d", code)
	}

	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	body := ""
	for _, in := range out {
		if m, ok := in.Value.(map[string]any); ok && in.Kind == "comment" && m["sticky"] == "round" {
			body, _ = m["body"].(string)
		}
	}
	if body == "" {
		t.Fatalf("no round note among the intentions: %+v", out)
	}
	if len(linesWith(body, "T.c")) == 0 {
		t.Fatalf("the round's comment does not name T.c, the one red its fix adds:\n%s", body)
	}
	for _, l := range linesWith(body, "T.c") {
		if strings.Contains(l, "red on the base") {
			t.Errorf("T.c is green on the base, yet its line says it red there: %q", l)
		}
	}
	onBase := strings.Join(linesWith(body, "red on the base"), "\n")
	for _, name := range []string{"T.a", "T.b"} {
		if !strings.Contains(onBase, name) {
			t.Errorf("the round's comment does not name %s as red on the base:\n%s", name, body)
		}
	}
	if strings.Contains(onBase, "T.c") {
		t.Errorf("the round's comment lists T.c among the reds on the base:\n%s", body)
	}
}

// Base not run
// Given the base cannot be tested (its run stopped),
// When the proof ends,
// Then it says the reds are unsorted, and does not call them the change's.
func TestBaseNotRunLeavesTheRedsUnsorted(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{},
		&verdict.Finding{Rule: "proof-over-time", Where: "proof-seconds", Message: "stopped past its seconds"})
	_, body := openedPR(t, map[string]string{})
	if !strings.Contains(body, "unsorted") {
		t.Errorf("the proof does not say the reds are unsorted:\n%s", body)
	}
	if strings.Contains(body, "the change's") {
		t.Errorf("the proof calls the unsorted reds the change's:\n%s", body)
	}
}

// testerTakes joins a fixture tester as testerGives does, each run
// taking its time: the change's changeTakes, the base's baseTakes. A run
// whose deadline comes first stops there, with the finding the tester
// gives a run stopped past its deadline.
func testerTakes(t *testing.T, change, base contract.TestOutcome, changeTakes, baseTakes time.Duration) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("WORKLINE_FORGE", "")
	t.Setenv("WORKLINE_ROLES_DIR", "../..")
	r := contract.NewRegistry()
	r.Join("tester", contract.Role{Tests: &contract.Tests{
		CommandRuns: func(string, string, map[string]any) (string, *verdict.Finding, error) {
			return "fake", nil, nil
		},
		Settings: func(map[string]any) (contract.TestSettings, error) {
			return contract.TestSettings{Command: "fake"}, nil
		},
		OnChange: func(_, rev string, patches []intent.Intention, _ contract.TestSettings, deadline time.Time, _ contract.TestScope) (contract.TestOutcome, *verdict.Finding) {
			o, takes := base, baseTakes
			if len(patches) > 0 {
				o, takes = change, changeTakes
			}
			if !deadline.IsZero() && time.Until(deadline) < takes {
				time.Sleep(time.Until(deadline))
				return contract.TestOutcome{}, &verdict.Finding{Rule: "proof-over-time", Where: "curator-proof-seconds",
					Message: "the proof ran past its time budget on the change: stopped; no proof, nothing proposed"}
			}
			time.Sleep(takes)
			o.At, o.Runs = rev, 1
			return o, nil
		},
	}})
	t.Cleanup(contract.UseForTest(r))
}

// Base sorted in its own window
// Given touched tests that take 0.6 of proof-seconds on the base as on
// the change, and one test red on the base,
// When the developer's proof runs a change,
// Then the base run ends and that test is listed "red on the base too",
// not counted as the change's.
func TestBaseRunsInItsOwnWindow(t *testing.T) {
	testerTakes(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		600*time.Millisecond, 600*time.Millisecond)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	p, c := Prove(repo, "", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{ProofSeconds: 1})
	if p.Result != devmark.Green || len(p.Red) != 0 || p.Unsorted != "" || c != nil {
		t.Errorf("proof = %+v, cap = %+v; want green, the base run in its own window", p, c)
	}
	if l := linesWith(devmark.ProofLines(p, nil), "red on the base too"); len(l) == 0 || !strings.Contains(strings.Join(l, "\n"), "T.base") {
		t.Errorf("the Verification does not list T.base as red on the base too:\n%s", devmark.ProofLines(p, nil))
	}
}

// Base run stopped, named right
// Given touched tests that run past proof-seconds on the base,
// When the base run is stopped,
// Then the reds stay unsorted, the reason naming the base's run stopped
// at proof-seconds, neither curator-proof-seconds nor "on the change".
func TestBaseRunStoppedSaysProofSeconds(t *testing.T) {
	testerTakes(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		0, 2*time.Second)
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	p, _ := Prove(repo, "", []intent.Intention{{Kind: "patch", Value: libDiff}}, nil, nil, Settings{ProofSeconds: 1})
	if p.Result != devmark.Red || len(p.Red) != 1 || len(p.OnBase) != 0 {
		t.Errorf("proof = %+v; want red, T.base unsorted", p)
	}
	said := devmark.ProofLines(p, nil) + ProofFindings("#3", p, nil)[0].Message
	if !strings.Contains(said, "the base's run stopped at proof-seconds (1 s)") {
		t.Errorf("the reason does not name the base's run stopped at proof-seconds (1 s):\n%s", said)
	}
	for _, wrong := range []string{"curator-proof-seconds", "on the change"} {
		if strings.Contains(said, wrong) {
			t.Errorf("the reason names %q:\n%s", wrong, said)
		}
	}
}

// Given the base run stopped at the tester's suite-max-seconds, when the
// proof ends, then its reason names that setting, not proof-seconds.
func TestBaseRunStoppedSaysSuiteMaxSeconds(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{},
		&verdict.Finding{Rule: "proof-over-time", Where: "suite-max-seconds", Message: "the run on the change stopped at the cap suite-max-seconds"})
	_, body := openedPR(t, map[string]string{})
	if !strings.Contains(body, "the base's run stopped at suite-max-seconds") || strings.Contains(body, "on the change") {
		t.Errorf("the reason does not name the base's run stopped at suite-max-seconds:\n%s", body)
	}
}
