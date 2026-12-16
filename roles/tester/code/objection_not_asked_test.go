package tester

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
)

// An objection's task over the tester's context budget: its agent is not
// asked, and the thread says so, with the cut of what it would have been
// given; never that an answer it never gave lacks a reason.
func TestAnswerNotAskedSaysWhyAndItsCut(t *testing.T) {
	t.Setenv("WORKLINE_AI", "claude")
	t.Setenv("WORKLINE_AGENT_OVER_BUDGET", "prompt too large: about 72024 tokens, over the role's budget of 60000")
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := verdict.SayCut(runDir, "the code the finding is on, `po.go`, given to the tester's agent is cut from 2627 to 1500 lines"); err != nil {
		t.Fatal(err)
	}
	a := answer{Thread: "t1", File: "po_test.go", URL: "https://example.invalid/mr/1"}
	if code := judgeAnswer(runDir, t.TempDir(), a, Settings{}); code != 1 {
		t.Fatalf("exit %d, want 1 (blocked)", code)
	}
	sayRefusal(runDir, a) // answerPost's reply in the thread
	said, err := intent.Read(filepath.Join(runDir, "out", "on-block.yaml"))
	if err != nil || len(said) != 1 {
		t.Fatalf("on-block.yaml: %+v, %v", said, err)
	}
	body, _ := said[0].Value.(map[string]any)["body"].(string)
	for _, want := range []string{"`prompt-over-budget`: the agent was not asked", "Not given whole: the code the finding is on, `po.go`"} {
		if !strings.Contains(body, want) {
			t.Errorf("the reply lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "no-reason") {
		t.Errorf("an answer never asked is refused for its reason:\n%s", body)
	}
}
