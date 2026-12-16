package scripts

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// judgeForm is the judge's form the meaning scorer reads
// (tests/evaluation/meaning, askerOf), as round-l.sh says it.
const judgeForm = "claude:<model>@<effort> or cmd:<command>"

// fakeRound is a prepared round's folder and a go on the PATH that logs
// each call with the judge it was given, and, for the chain scorer's
// test, writes the summary and one finding, as a round with a reviewer's
// findings would.
func fakeRound(t *testing.T) (round, path, log string) {
	t.Helper()
	round, path = t.TempDir(), t.TempDir()
	log = filepath.Join(path, "go.log")
	if err := os.WriteFile(filepath.Join(round, "round.yaml"), []byte("copies: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/usr/bin/env bash
echo "$* WORKLINE_JUDGE=$WORKLINE_JUDGE" >> "` + log + `"
if [ "$1" = test ]; then
  echo '# Round L' > "$WORKLINE_ROUND/score/summary.md"
  echo '{"arm":"round-l"}' > "$WORKLINE_EVAL_FINDINGS"
fi
`
	if err := os.WriteFile(filepath.Join(path, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return round, path, log
}

func roundL(t *testing.T, path string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"round-l.sh"}, args...)...)
	cmd.Env = append(os.Environ(), "PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

// Given round-l.sh with no argument, When it prints its usage, Then the
// judge's form is shown.
func TestRoundLUsageShowsTheJudgesForm(t *testing.T) {
	out, code := roundL(t, "")
	if code != 3 {
		t.Fatalf("exit %d, want 3:\n%s", code, out)
	}
	if !strings.Contains(out, "--judge claude:<model>@<effort> | cmd:<command>") || !strings.Contains(out, judgeForm) {
		t.Errorf("the usage does not show the judge's form %q:\n%s", judgeForm, out)
	}
}

// Given a judge in another form, When round-l.sh score starts, Then it
// refuses at once, naming the form, before any test runs.
func TestRoundLRefusesAWrongJudgeEarly(t *testing.T) {
	round, path, log := fakeRound(t)
	for _, judge := range []string{"claude:opus", "claude", "opus", "claude:@high", "claude:opus@", "cmd:", ""} {
		out, code := roundL(t, path, "score", round, "--judge", judge)
		if code != 3 || !strings.Contains(out, "refused: --judge "+judge+": "+judgeForm) {
			t.Errorf("--judge %q: exit %d, want 3 naming the form:\n%s", judge, code, out)
		}
	}
	if c := calls(t, log); c != "" {
		t.Errorf("a refused judge ran go:\n%s", c)
	}
	if _, err := os.Stat(filepath.Join(round, "score")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused judge made %s/score: %v", round, err)
	}
}

// Given a judge in the form, When round-l.sh score runs, Then the chain
// scorer and the meaning scorer are each given it, and the score ends 0.
func TestRoundLGivesItsJudgeToBothScorers(t *testing.T) {
	for _, judge := range []string{"claude:opus@medium", "cmd:cat"} {
		round, path, log := fakeRound(t)
		out, code := roundL(t, path, "score", round, "--judge", judge)
		if code != 0 {
			t.Fatalf("--judge %q: exit %d, want 0:\n%s", judge, code, out)
		}
		c := calls(t, log)
		if !strings.Contains(c, "-run ^TestRoundChains$ -v ./tests/evaluation/ WORKLINE_JUDGE="+judge+"\n") ||
			!strings.Contains(c, "run ./tests/evaluation/meaning -findings "+round+"/score/findings.jsonl -judge "+judge+" ") {
			t.Errorf("--judge %q: not given to both scorers:\n%s", judge, c)
		}
	}
}
