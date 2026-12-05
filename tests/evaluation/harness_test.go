package evaluation

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The harness's own parts, with no agent: what the judge reads of a run's
// pushes, which calls are the role's own, and what the played role's
// environment keeps.

func TestPushedDiffReadsWhatMoved(t *testing.T) {
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env := hermetic()
	setup := "git init -q -b main && printf 'one\\n' > a.txt && git add . && git commit -qm start" +
		" && git init -q --bare ../origin.git && git remote add origin ../origin.git" +
		" && git checkout -q -b kept && printf 'kept\\n' > k.txt && git add . && git commit -qm kept" +
		" && git checkout -q main && git push -q origin main kept"
	if err := sh(repo, env, setup); err != nil {
		t.Fatal(err)
	}
	r := &run{repo: repo, branchesBefore: originBranches(repo)}
	if got := pushedDiff(r); len(got) != 0 {
		t.Fatalf("nothing pushed yet, got:\n%s", got)
	}
	// The run moves main, makes a branch, leaves kept as it was.
	run := "printf 'main moved\\n' >> a.txt && git commit -qam main && git push -q origin main" +
		" && git checkout -q -b workline/tester/issue-3 && printf 'test\\n' > t.txt && git add . && git commit -qm test" +
		" && git push -q origin workline/tester/issue-3"
	if err := sh(repo, env, run); err != nil {
		t.Fatal(err)
	}
	got := string(pushedDiff(r))
	for _, want := range []string{"# the branch workline/tester/issue-3", "+test"} {
		if !strings.Contains(got, want) {
			t.Errorf("pushedDiff lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"kept", "main moved", "# the branch main"} {
		if strings.Contains(got, not) {
			t.Errorf("pushedDiff holds %q, which the run did not push as a branch:\n%s", not, got)
		}
	}
}

func TestPushedDiffWithNoOrigin(t *testing.T) {
	if got := pushedDiff(&run{repo: filepath.Join(t.TempDir(), "repo")}); len(got) != 0 {
		t.Fatalf("no origin, got:\n%s", got)
	}
}

func TestOwnCallsLeaveTheJudgeOut(t *testing.T) {
	r := &run{}
	r.res.Calls = []call{{Task: ""}, {Task: "judge"}, {Task: "part"}, {Task: "judge"}}
	if got := ownCalls(r); got != 2 {
		t.Fatalf("ownCalls = %d, want 2: the role's question and its part, not the judge's two", got)
	}
	if got := ownCalls(&run{}); got != 0 {
		t.Fatalf("no call, ownCalls = %d", got)
	}
}

func TestHermeticKeepsTheMeasureOut(t *testing.T) {
	for k, v := range map[string]string{
		"WORKLINE_EVAL": "claude", "WORKLINE_EVAL_KEEP": "/x", "WORKLINE_HELDOUT_TOKENS": "9",
		"WORKLINE_JUDGE_AT_LEAST": "provider", "CI": "true", "GITHUB_ACTIONS": "true",
		"WORKLINE_JUDGE": "claude:opus", "WORKLINE_AI": "claude",
	} {
		t.Setenv(k, v)
	}
	env := hermetic()
	for _, gone := range []string{"WORKLINE_EVAL=", "WORKLINE_EVAL_KEEP=", "WORKLINE_HELDOUT_TOKENS=", "WORKLINE_JUDGE_AT_LEAST=", "CI=", "GITHUB_ACTIONS="} {
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, gone) }) {
			t.Errorf("the role's environment holds %s…, the measure's or the CI's", gone)
		}
	}
	// The engine reads WORKLINE_JUDGE as the judge of the role's own
	// questions: the role keeps it, its judge unchanged by the measure.
	for _, kept := range []string{"WORKLINE_JUDGE=claude:opus", "WORKLINE_AI=claude", "GIT_CONFIG_GLOBAL=/dev/null"} {
		if !slices.Contains(env, kept) {
			t.Errorf("the role's environment lacks %s", kept)
		}
	}
}
