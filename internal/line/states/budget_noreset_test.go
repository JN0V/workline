package states

import (
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// A GitLab answer without RateLimit-Reset says no reset time: the line
// prints none, never a time of 1970 (#2534).
func TestBudgetSaysNoResetTimeWhenNoneSent(t *testing.T) {
	t.Setenv(forge.RateWaitEnv, "")
	sleep = func(time.Duration) {}
	defer func() { sleep = time.Sleep }()
	f := budgeted{b: forge.Budget{Resource: "api", Remaining: 50, Limit: 1000}}

	res := &Result{}
	said, _ := waitBudget(res, f, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if strings.Contains(said, "00:00 UTC") || !strings.Contains(said, "no reset time said") {
		t.Errorf("waitBudget said %q, want no reset time said", said)
	}

	res = &Result{}
	doseBudget(res, &routing.Config{ReconcileMax: 10}, f)
	if len(res.Findings) != 1 {
		t.Fatalf("findings %v, want the dose", res.Findings)
	}
	if m := res.Findings[0].Message; strings.Contains(m, "1970") || !strings.Contains(m, "the forge said no reset time") {
		t.Errorf("doseBudget said %q, want the forge said no reset time", m)
	}
}
