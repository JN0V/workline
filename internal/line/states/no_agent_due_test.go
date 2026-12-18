package states

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// The issues due that ask no agent, said apart
// Given #3 judged stale, a block the line writes with no agent, and #5
// waiting for its tests, the tester's step,
// When the reconciler lists the issues due, in CI,
// Then both are due, and #3 alone is said to ask no agent: the CI job
// gives the agent's try to #5 when the agent is out of reach.
func TestReconcileListSaysTheIssuesThatAskNoAgent(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}}\n")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	issues := []forge.FakeItem{
		{ID: 3, Title: "Multiply a list", Labels: []string{"workline:ready"},
			Labeled: map[string]string{"workline:ready": "2026-09-01T09:00:00Z"},
			Body:    "## Need\n\nI want to multiply a list.\n\n## Scope\n\n- `lib.sh`: `multiply_all()`.\n",
			Comments: []forge.FakeComment{{Body: `<!-- workline:line-record {"state":"ready","body":"0","hops":1,"v":1,"weigh":{"key":"stale:ready:2026-09-01T09:00:00Z","asked":"2026-10-02T09:00:00Z","answer":"go","why":"multiply_all is gone."}} -->` +
				"\n<!-- workline:sticky=line/state -->"}}},
		{ID: 5, Title: "Add", Body: "## Need\n\nx\n", Labels: []string{"workline:needs-tests"}},
	}
	data, err := json.Marshal(forge.FakeState{Issues: issues})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	res := reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "fake:" + file,
		Inputs: map[string]string{ReconcileInput: "list"}})
	if !slices.Contains(res.Due, 3) || !slices.Contains(res.Due, 5) {
		t.Fatalf("due %v, want #3 and #5: %q", res.Due, res.Summary)
	}
	if !slices.Equal(res.NoAgent, []int{3}) {
		t.Errorf("no agent %v, want #3 alone", res.NoAgent)
	}
}
