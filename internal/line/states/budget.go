package states

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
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
	said, deferred, _ = waitBudgetRead(res, f, now)
	return said, deferred
}

// waitBudgetRead is waitBudget, and the budget it read, for a later read
// of the same run to spare its call (quotaReruns); nil when it read none,
// its read failed, or it waited for the reset since.
func waitBudgetRead(res *Result, f forge.Forge, now time.Time) (said string, deferred bool, read *forge.Budget) {
	// A call refused for the rate half-way, its own or a role's, waits
	// for a reset as close, rather than stopping the step.
	if os.Getenv(forge.RateWaitEnv) == "" {
		_ = os.Setenv(forge.RateWaitEnv, BudgetWaitMax.String()) // a process's own environment: never fails on a valid name
	}
	bf, ok := f.(forge.Budgeted)
	if !ok {
		return "", false, nil
	}
	b, err := bf.Budget()
	if err != nil {
		return "", false, nil
	}
	if !b.Low() {
		return "", false, &b
	}
	resets := "reset at " + b.Reset.UTC().Format("15:04 UTC")
	if b.Reset.IsZero() { // GitLab's answer without RateLimit-Reset: no time of 1970
		resets = "no reset time said"
	}
	left := fmt.Sprintf("API budget low: %d of %d %s calls left this hour, %s",
		b.Remaining, b.Limit, b.Resource, resets)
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
	return said, deferred, nil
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
		Message: fmt.Sprintf("the token has %d of its %d %s calls left (%d%%), under %d%%: %d steps this run, not reconcile-max's %d, the urgent first; %s",
			b.Remaining, b.Limit, b.Resource, b.Share(), forge.HoldUnder, n, cfg.ReconcileMax, b.Resets())})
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

// RerunInput, `rerun`: `true`, a reconciler that lists the steps due
// (ReconcileInput) still runs again the line's runs the API quota killed
// (quotaReruns), as one that runs the steps itself always does; `only`,
// the reconciler does that alone, nothing else read: a CI job apart,
// with the rights to comment and run again, the reconciler's own
// reading only.
const RerunInput = "rerun"

// RerunWindow is how far back the line's failed runs are listed for the
// quota (#2511): a run failed for a day is no longer worth running
// unasked, nor its giving up worth saying. A choice; a person may change
// it. A run is taken for one the quota killed within quotaLookBack only.
const RerunWindow = 24 * time.Hour

// quotaHour is the forge's quota window: the current one started an
// hour before its reset.
const quotaHour = time.Hour

// quotaLookBack bounds the runs looked at for ones the quota killed to
// those ended in the quota windows just over, before the current one started:
// the window before it, and one more, as the reconcile in the hour after
// the quota ran out is deferred while the budget is low, and a window
// starts only on the first call after the reset. A run failed earlier,
// whatever for, is left alone: run again unasked, it would spend again
// what it spent (agent tokens, for a develop run). GitLab's RateLimit-Reset
// ends a minute, not an hour: there the bound only holds a run an hour
// before it is looked at; its log tells the quota (QuotaKilled).
const quotaLookBack = 2 * quotaHour

// rerunMarker is the record that the reconciler ran run id again, once;
// gaveUpMarker, that it gave up on it, said once.
func rerunMarker(id int64) string  { return forge.Marker(fmt.Sprintf("rerun %d", id)) }
func gaveUpMarker(id int64) string { return forge.Marker(fmt.Sprintf("rerun-gave-up %d", id)) }

// unaskedMarker, written into the comment of rerunMarker when the re-run
// it records was refused, takes that record back: the re-run never
// started, so it is not the one allowed, and the next reconcile asks it
// again.
func unaskedMarker(id int64) string { return forge.Marker(fmt.Sprintf("rerun-unasked %d", id)) }

// quotaReruns runs again, once, the failed jobs of each run of the line's
// own workflows that the forge's API quota killed, in the last
// RerunWindow (#2511). A run counts as killed by the quota when all
// hold: it ended in the quota windows just over — before the reset the
// forge's budget says now, less an hour, and within quotaLookBack of
// that —, that budget is not low, the reset come, and its failed jobs
// name the quota (forge.Reruns.QuotaKilled: GitHub's annotations, else
// the job's log; GitLab's log). Hours follow each other: every failed
// run ends in an hour over once, so the end alone tells nothing; a run
// that failed for another reason is left alone. A job's text can be
// forged (#2489): such a run is run again once, no more.
// With the budget low, nothing is run again: the next reconcile, after
// the reset, does. Before a re-run, a comment carrying
// `<!-- workline:rerun <id> -->` is written on the run's pull request,
// or its issue: a run with that marker is never run again, and failed
// once more, or its pull request's head moved, it is given up, said once there
// (`<!-- workline:rerun-gave-up <id> -->`), naming the quota. A run with
// neither, the reconciler's own, is run again on its first attempt only,
// and said in the summary alone. What it did is returned, for the
// summary; "" when nothing. read is the budget the run read already
// (waitBudgetRead), nil when none: said with no limit, no run is taken
// for one the quota killed, so none is listed, at no call.
func quotaReruns(res *Result, f forge.Forge, b forge.Backlog, now time.Time, read *forge.Budget) string {
	rr, ok := f.(forge.Reruns)
	if !ok || (read != nil && read.Limit <= 0) {
		return ""
	}
	warn := func(where, msg string) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "quota-rerun", Level: "warn", Where: where, Message: msg})
	}
	runs, err := rr.FailedRuns(now.Add(-RerunWindow))
	if err != nil {
		warn("", "the line's failed runs unread, none run again for the API quota: "+err.Error())
		return ""
	}
	if len(runs) == 0 {
		return ""
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		warn("", "the open pull requests unread, no failed run run again for the API quota: "+err.Error())
		return ""
	}
	var (
		budget            forge.Budget
		known, asked      bool
		rerun, wait, gave []string
	)
	if read != nil && !read.Reset.IsZero() { // with no reset said, read again as the re-run needs it (forge.QuotaOf)
		budget, known, asked = *read, true, true
	}
	for _, r := range runs {
		name := fmt.Sprintf("run %d (%s)", r.ID, cmp.Or(r.Name, r.Workflow))
		target, has := runTarget(r, mrs)
		var comments []string
		if has {
			if comments, err = b.Comments(target); err != nil {
				warn(target.String(), fmt.Sprintf("its comments unread, %s not run again for the API quota: %v", name, err))
				continue
			}
		}
		marked := func(m string) bool {
			return slices.ContainsFunc(comments, func(c string) bool { return strings.Contains(c, m) })
		}
		giveUp := func(why string) {
			gave = append(gave, name)
			if !has {
				return
			}
			body := fmt.Sprintf("The CI %s, of %s, failed in an hour whose API quota was spent: the reconciler gives up on it, %s. "+
				"What it was to do stays undone: run it again by hand once the quota allows, or start its step anew.", name, r.Workflow, why)
			if err := f.Comment(target, body, gaveUpMarker(r.ID)); err != nil {
				warn(target.String(), fmt.Sprintf("giving up on %s not said: %v", name, err))
			}
		}
		switch {
		case has && marked(gaveUpMarker(r.ID)):
			continue // said once
		case has && marked(rerunMarker(r.ID)) && !marked(unaskedMarker(r.ID)):
			giveUp("it failed again after its one re-run for the API quota")
			continue
		case !has && r.Attempt > 1:
			gave = append(gave, name+" failed again after a re-run")
			continue
		}
		if !asked {
			asked = true
			budget, known, err = forge.QuotaOf(f)
			if err != nil {
				warn("", "the API budget unread, no failed run run again for the quota: "+err.Error())
			}
		}
		end := r.Ended()
		switch {
		case !known || end.IsZero():
			continue // the quota not said: no run is taken for one it killed
		case !end.Before(budget.Reset.Add(-quotaHour)):
			continue // failed in this quota window: not the quota's, or not yet reset
		case end.Before(budget.Reset.Add(-quotaHour - quotaLookBack)):
			continue // failed in an older window: not the quota just spent's
		case budget.Low():
			wait = append(wait, name)
			continue // the next hour's reconcile, after the reset
		}
		// Ended in an hour over, as every failed run is an hour later: the
		// failed jobs say whether the quota refused it; any other failure
		// is left alone, run again it would spend again what it spent.
		killed, err := rr.QuotaKilled(r)
		if err != nil {
			warn("", fmt.Sprintf("why %s failed unread, not run again for the API quota: %v", name, err))
			continue
		}
		if !killed {
			continue
		}
		switch {
		case !has && r.Attempt != 1:
			gave = append(gave, name+" not run again: no issue nor pull request to record it on")
			continue
		}
		// A run for a pull request's branch acts on its head: moved, a
		// re-run would act on an old one. One on another branch, the
		// default's, checks out its head as it starts.
		if r.Branch != "" && r.Head != "" && slices.ContainsFunc(mrs, func(m forge.MergeRequest) bool { return m.Branch == r.Branch }) {
			head, err := rr.BranchHead(r.Branch)
			if err != nil {
				warn(r.Branch, fmt.Sprintf("its head unread, %s not run again for the API quota: %v", name, err))
				continue
			}
			if head != "" && head != r.Head {
				giveUp(fmt.Sprintf("its branch %s moved since (%s, the run's %s): run again, it would act on an old head", r.Branch, wording.Short(head), wording.Short(r.Head)))
				continue
			}
		}
		if has {
			body := fmt.Sprintf("The CI %s, of %s, failed at %s, in an hour whose API quota was spent; the quota has reset since: "+
				"its failed jobs are run again, once. Should it fail again, the reconciler gives up on it and says so here.",
				name, r.Workflow, end.UTC().Format("2006-01-02 15:04 UTC"))
			record := f.Comment
			if marked(unaskedMarker(r.ID)) {
				// Its record taken back, a re-run refused: the same comment, recorded again.
				record = func(t forge.Target, body, marker string) error { return f.Sticky(t, body, marker, true) }
			}
			if err := record(target, body, rerunMarker(r.ID)); err != nil {
				warn(target.String(), fmt.Sprintf("the re-run of %s not recorded, so not run again: %v", name, err))
				continue
			}
		}
		if err := rr.Rerun(r.ID); err != nil {
			warn("", fmt.Sprintf("%s not run again: %v", name, err))
			if has {
				// Never started, the re-run is not the one allowed: its record taken back, the next reconcile asks it again.
				body := fmt.Sprintf("The CI %s, of %s, failed in an hour whose API quota was spent; its re-run was refused (%s): "+
					"the next reconcile asks it again.\n\n%s", name, r.Workflow, forge.Unmarked(err.Error()), unaskedMarker(r.ID))
				if err := f.Sticky(target, body, rerunMarker(r.ID), false); err != nil {
					warn(target.String(), fmt.Sprintf("the refused re-run of %s not taken back, so counted as its one: %v", name, err))
				}
			}
			continue
		}
		rerun = append(rerun, name)
	}
	var said []string
	if len(rerun) > 0 {
		said = append(said, fmt.Sprintf("%d %s the API quota killed run again: %s", len(rerun), wording.Plural(len(rerun), "run", "runs"), strings.Join(rerun, ", ")))
	}
	if len(wait) > 0 {
		said = append(said, fmt.Sprintf("%d %s the API quota killed waiting for its reset: %s", len(wait), wording.Plural(len(wait), "run", "runs"), strings.Join(wait, ", ")))
	}
	if len(gave) > 0 {
		said = append(said, fmt.Sprintf("%d %s the API quota killed given up: %s", len(gave), wording.Plural(len(gave), "run", "runs"), strings.Join(gave, ", ")))
	}
	return strings.Join(said, "; ")
}

// runTarget is where a run's re-run is recorded: the issue or pull
// request its name ends on (`#<n>`, `!<n>`, as the develop workflow's
// runs are named), else the pull request the forge says it is for (an
// apply run's, its triggering run's: forge.Run.PullRequest), else the
// open pull request of its branch.
func runTarget(r forge.Run, mrs []forge.MergeRequest) (forge.Target, bool) {
	if words := strings.Fields(r.Name); len(words) > 0 {
		last := words[len(words)-1]
		if n, err := strconv.Atoi(last[1:]); err == nil && n > 0 {
			switch last[0] {
			case '#':
				return forge.Target{Kind: "issue", ID: n}, true
			case '!':
				return forge.Target{Kind: "merge-request", ID: n}, true
			}
		}
	}
	if r.PullRequest > 0 {
		return forge.Target{Kind: "merge-request", ID: r.PullRequest}, true
	}
	for _, m := range mrs {
		if r.Branch != "" && m.Branch == r.Branch && m.Here {
			return forge.Target{Kind: "merge-request", ID: m.ID}, true
		}
	}
	return forge.Target{}, false
}
