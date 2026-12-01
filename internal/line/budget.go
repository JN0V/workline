package line

import (
	"fmt"
	"os"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/routing"
)

// BudgetWaitMax is the longest a run of the line waits in place for the
// forge's API budget to be reset (#804). Short: a CI job waiting holds a
// runner, and on a busy hour twenty runs waiting would hold every runner
// a free plan gives, the pull requests' tests queued behind them. A reset
// further off defers the run to the hourly reconciler, which runs after
// it.
const BudgetWaitMax = 5 * time.Minute

// sleep is how the line waits; a test's own.
var sleep = time.Sleep

// waitBudget reads, before a run of the line reads its issues, what the
// token has left of the forge's API budget, when the forge says it at no
// cost (forge.Budgeted): a busy hour of the line spends a CI job's token
// (#804). Under a tenth, the run waits for its reset when it comes within
// BudgetWaitMax; further off, the run is deferred (defer true): it reads
// and runs nothing, and the issue's step stays due for the reconciler.
// What it did is returned, for the summary, and is a finding; "" when
// the budget is not low. A forge that does not answer is said by the
// run's first read.
func waitBudget(res *Result, f forge.Forge, now time.Time) (said string, deferred bool) {
	// A call refused for the rate half-way, its own or a role's, waits
	// for a reset as close, rather than stopping the step.
	if os.Getenv(forge.RateWaitEnv) == "" {
		_ = os.Setenv(forge.RateWaitEnv, BudgetWaitMax.String()) // a process's own environment: never fails on a valid name
	}
	bf, ok := f.(forge.Budgeted)
	if !ok {
		return "", false
	}
	b, err := bf.Budget()
	if err != nil || !b.Low() {
		return "", false
	}
	left := fmt.Sprintf("API budget low: %d of %d %s calls left this hour, reset at %s",
		b.Remaining, b.Limit, b.Resource, b.Reset.UTC().Format("15:04 UTC"))
	wait := max(b.Reset.Sub(now).Truncate(time.Second)+time.Second, 0)
	rule := "api-budget-low"
	switch {
	case wait > BudgetWaitMax:
		rule, deferred = "api-budget-deferred", true
		said = fmt.Sprintf("%s, %s away, over the %d min a run waits: deferred, nothing run: the hourly reconciler runs what is due after the reset",
			left, minutes(wait), int(BudgetWaitMax.Minutes()))
	default:
		said = fmt.Sprintf("%s: waited %s for it before reading the issues", left, minutes(wait))
		fmt.Fprintf(os.Stderr, "workline: %s: waiting %s for it\n", left, minutes(wait))
		sleep(wait)
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Level: "warn", Message: said})
	return said, deferred
}

// doseBudget reads again, the issues read, what the token has left
// (#2460): under forge.HoldUnder percent, the reconcile starts fewer
// steps than reconcile-max, in proportion to what is left
// (forge.Budget.Dose), the urgent ones first as always (startDue): a
// flood of new issues spends no more of an hour's calls than issue work
// can afford. The config returned is cfg, or a copy with the dose as its
// reconcile-max; a budget unread, or not said, doses nothing.
func doseBudget(res *Result, cfg *routing.Config, f forge.Forge) *routing.Config {
	bf, ok := f.(forge.Budgeted)
	if !ok {
		return cfg
	}
	b, err := bf.Budget()
	if err != nil {
		return cfg
	}
	n := b.Dose(cfg.ReconcileMax)
	if n >= cfg.ReconcileMax {
		return cfg
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: BudgetDosed, Level: "info",
		Message: fmt.Sprintf("the token has %d of its %d %s calls left (%d%%), under %d%%: %d steps this run, not reconcile-max's %d, the urgent first; the quota resets at %s",
			b.Remaining, b.Limit, b.Resource, b.Share(), forge.HoldUnder, n, cfg.ReconcileMax, b.Reset.UTC().Format("2006-01-02 15:04 UTC"))})
	c := *cfg
	c.ReconcileMax = n
	return &c
}

// BudgetDosed is the finding of a reconcile starting fewer steps on a low
// budget (doseBudget).
const BudgetDosed = "api-budget-dosed"

// minutes says a wait in minutes, or seconds under one.
func minutes(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
}
