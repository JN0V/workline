package states

import (
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
)

// Apply stuck: Given an apply error that has failed twice, When the
// failure comment is written, Then it says the tries are spent and the
// issue goes to Blocked, not that the line runs again.
func TestFailureCommentSaysAnApplyErrorAtItsBudgetIsStuck(t *testing.T) {
	at := time.Date(2026, 11, 5, 8, 0, 0, 0, time.UTC)
	o := verdict.Outcome{Kind: verdict.MachineError, Of: ApplyKind, Said: "the diff does not apply"}
	e := (*Errors)(nil).with(o, at).with(o, at.Add(time.Hour))
	if e.By[ApplyKind] != ApplyBudget {
		t.Fatalf("setup: %d apply failures, want %d", e.By[ApplyKind], ApplyBudget)
	}
	body := failedBody(e, "developer")
	if !strings.Contains(body, "its tries are spent") || !strings.Contains(body, "Blocked") {
		t.Errorf("the comment of an apply error at its budget does not say it is stuck and goes to Blocked:\n%s", body)
	}
	if strings.Contains(body, "2 of 2 tries") || strings.Contains(body, "runs the developer again") {
		t.Errorf("the comment of an apply error at its budget says a run will come:\n%s", body)
	}
}

// A weighing failed: Given the product owner's run on the line's
// question failed, the record still holding the issue's own step's
// error, When its record is written, Then the issue's comment says the
// product owner's run failed, its error, and when it is asked again,
// its labels kept, never the step's error.
func TestFailedWeighingIsSaidOnTheIssue(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "ann")
	at := clock().UTC()
	e := (*Errors)(nil).with(verdict.Outcome{Kind: verdict.MachineError, Of: "run", Said: "agent unavailable"}, at)
	step := (*Errors)(nil).with(verdict.Outcome{Kind: verdict.MachineError, Of: "run", Said: "the tester's run failed"}, at.Add(-time.Hour))
	w := StateWrite{Issue: id, FailedWeigh: true, Record: Record{State: "tests", Body: "4ddd2750a5af", V: recordV, Errors: step,
		Weigh: &Weigh{Key: "wip:ready:x", Asked: at.Format(time.RFC3339), Errors: e}}}
	if err := writeState(f, cfg, repo, w, "product-owner"); err != nil {
		t.Fatal(err)
	}
	_, states := blockCalls(t, f, id)
	if len(states) != 1 || !strings.Contains(states[0], "saw the product owner's run on this issue fail (run)") ||
		!strings.Contains(states[0], "**Why**: agent unavailable") || !strings.Contains(states[0], "1 of 2 tries") {
		t.Errorf("the failed weighing is not said on the issue:\n%v", states)
	}
	if len(states) == 1 && strings.Contains(states[0], "**Why**: the tester's run failed") {
		t.Errorf("the failed weighing is said with the step's error:\n%v", states)
	}
}
