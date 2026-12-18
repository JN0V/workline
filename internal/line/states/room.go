package states

// Who goes first, and room that frees up (ADR-0059, amended 2026-11-03,
// #960). The reconciler starts the steps due the one waiting longest
// first: a first step in its state waits since the state's label was put
// on, a step due again in the same state since its last run. A step
// started waits anew from then, behind the others: with more due than
// reconcile-max, each starts within a bounded number of runs, whatever
// its age. And an event that moved an issue, asked with `--input
// room=true`, lists besides it the issues whose step waited for room in
// a state with a limit, due now: room that frees up wakes them at once,
// not at the next reconcile.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// RoomInput, `true` with `--input reconcile=list` on an event naming an
// issue, lists besides it the issues waiting for room that have it now:
// for the CI job that moved a state to start each one's run.
const RoomInput = "room"

// dueStep is a step the reconciler found due, counted in reconcile-max:
// at, its issue in the walk's; step, the role to wake, or block, a write
// its own run makes with no agent.
type dueStep struct {
	at    int
	step  *stateStep
	block *StateWrite
}

// since is how long d waited to run: a block, the line's own write, goes
// first.
func (d dueStep) since() time.Time {
	if d.step == nil {
		return time.Time{}
	}
	return d.step.since
}

// startDue starts the steps due, priority 1 first, then the one waiting
// longest, up to reconcile-max with those started already. A step whose
// next state filled up with a step started before it in this run waits:
// said, its wait written when it is run here; in CI (list) left to the
// next event or run, no run started only to say it.
func startDue(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, b forge.Backlog, issues []forge.Issue, dues []dueStep, t *tally, started *int, list bool) {
	slices.SortStableFunc(dues, func(x, y dueStep) int { return x.since().Compare(y.since()) })
	first := slices.DeleteFunc(slices.Clone(dues), func(d dueStep) bool { return record.Priority(issues[d.at]) != 1 })
	dues = append(first, slices.DeleteFunc(dues, func(d dueStep) bool { return record.Priority(issues[d.at]) == 1 })...)
	for _, d := range dues {
		id := issues[d.at].ID
		where := fmt.Sprintf("#%d", id)
		if *started >= cfg.ReconcileMax {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-left", Level: "info", Where: where,
				Message: fmt.Sprintf("due, past reconcile-max (%d) this run: the next run starts it", cfg.ReconcileMax)})
			continue
		}
		if d.step != nil && d.step.next != "" && !d.step.judged && cfg.Limit(d.step.next) > 0 {
			why, _, err := waits(cfg, b, d.step.from, issues[d.at], d.step.since, &issues, t)
			if err != nil {
				res.Status = worst(res.Status, verdict.Block)
				res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unread", Where: where, Message: err.Error()})
				continue
			}
			if why != "" {
				// Full since its step was found due, by the steps of this
				// run: the product owner weighs it, as any step into a
				// state at its WIP number (decide).
				res.Findings = slices.DeleteFunc(res.Findings, func(f verdict.Finding) bool { return f.Rule == "state-wakes" && f.Where == where })
				holds := strings.TrimSuffix(why, roomSuffix(d.step.from))
				wf := wipFacts(d.step.from, issues[d.at], d.step.write.Record.Labeled, holds)
				switch w, ask := weighOn(res, cfg, d.step.rec, d.step.rec.State != "", d.step.from, id, issues[d.at].Body, wf); {
				case ask != nil && leftOut(o, ask.role):
					weighSkipped(res, ask) // the product owner left out of this run: it waits, said
					if w := waiting(res, d.step.from, why, d.step.rec, where, id); w != nil && !list {
						keepState(res, cfg, f, spec, o, *w, "")
					}
					continue
				case ask != nil:
					d.step = ask
				case w != nil && w.Answer == WeighGo:
					res.Findings = append(res.Findings, verdict.Finding{Rule: "state-wakes", Level: "info", Where: where,
						Message: fmt.Sprintf("its state, %s, wakes the %s: %s", d.step.from.Name, d.step.role, judgedWhy(holds, w))})
				default:
					if w != nil && w.Answer == WeighWait {
						why = judgedWhy(holds, w) + roomSuffix(d.step.from)
					}
					// A person's answer is read at the issue's own step,
					// which blocks it: here it waits meanwhile.
					if w := waiting(res, d.step.from, why, d.step.rec, where, id); w != nil && !list {
						keepState(res, cfg, f, spec, o, *w, "")
					}
					continue
				}
			}
		}
		*started++
		if d.step != nil {
			anticipate(cfg, &issues[d.at], d.step.next) // the steps after it see it in its next state
			t.moved[id] = true                          // its tests, the tester's result, not in what the run read before
		}
		switch {
		case list: // its own run blocks it, past the cap: nothing written here
			res.Due = append(res.Due, id)
			if d.step == nil || d.step.ai == "none" {
				res.NoAgent = append(res.NoAgent, id)
			}
		case d.block != nil:
			keepState(res, cfg, f, spec, o, *d.block, "")
		default:
			runStateStep(res, cfg, f, spec, o, *d.step)
		}
	}
}

// roomDue adds to res.Due, besides those in it, the issues whose step
// waits for room in a state with a limit, and has it now: the room the
// event's move freed, or one an event before missed; it returns them.
// Their steps alone, up to reconcile-max of those that would start, the
// one more read a state to say it waits not counted; a state still full
// is not read further, nor one whose room the issues read before, in the
// backlog's order, fill (#2378): each read costs calls of the token's
// quota.
// Longest first holds among the issues read, not among all that wait:
// how long one waited is in its comments and timeline, the read capped
// here, the listing saying no time. With more waiting than room, one
// later in the backlog's order waits for the next event, or the hourly
// reconciler, which reads them all and starts the one waiting longest
// first. What it could not read is said, the reconciler starting them
// within the hour.
func roomDue(res *Result, cfg *routing.Config, o runner.Options) []int {
	unread := func(err error) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "room-unread", Level: "warn", Where: "issues",
			Message: "the issues waiting for room not read; the reconciler starts them: " + forge.Said(err)})
	}
	f, spec, err := openForge(o)
	if err != nil {
		unread(err)
		return nil
	}
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil
	}
	issues, err := b.Issues()
	if err != nil {
		unread(err)
		return nil
	}
	record.Order(issues)
	x, t := newScopeIndex(o.Repo), newTallyFor(o)
	// room: the steps each state with a limit may still take, 0 when full;
	// found: the due steps read for it so far. An issue is read (its
	// comments and timeline, calls of the token's quota, #2378) only while
	// its next state has room for those found and one more, said to wait
	// (startDue), and the run for one more started: the rest wait for the
	// next event or the hourly reconciler.
	// starts: the due steps read that would start, each within its
	// state's room; reconcile-max caps them, not the one more a state read
	// only to say it waits (#2378).
	room, found := map[string]int{}, map[string]int{}
	starts := 0
	var dues []dueStep
	read := &Result{} // what the line says of each: its own event's, not this one's
	for i, is := range issues {
		if cfg.ReconcileMax > 0 && starts >= cfg.ReconcileMax {
			break
		}
		if slices.Contains(res.Due, is.ID) {
			continue
		}
		s, name, _ := cfg.Wakes(is.Labels, IssueEvent)
		if name == "" || s.Next == "" || cfg.Limit(s.Next) == 0 {
			continue
		}
		if _, seen := room[s.Next]; !seen {
			why, _, err := waits(cfg, b, s, forge.Issue{}, time.Time{}, &issues, t)
			if err != nil {
				unread(err)
				return nil
			}
			room[s.Next] = roomIn(cfg, s.Next, issues, why != "")
		}
		if room[s.Next] == 0 || found[s.Next] > room[s.Next] {
			continue
		}
		step, _, err := stateOf(read, cfg, b, is, &issues, x, t)
		if err != nil {
			unread(err)
			continue
		}
		if step != nil { // a write with no agent, a wait or a block, is the reconciler's
			dues = append(dues, dueStep{at: i, step: step})
			found[s.Next]++
			if found[s.Next] <= room[s.Next] {
				starts++
			}
		}
	}
	before, started := len(res.Due), 0
	startDue(res, cfg, f, spec, o, b, issues, dues, t, &started, true)
	woken := res.Due[before:]
	for _, n := range woken {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-room", Level: "info", Where: fmt.Sprintf("#%d", n),
			Message: "its next state has room now: its step due"})
	}
	return woken
}

// roomIn is how many more open issues state may take: its limit less
// the open issues its label is on, one at least when not full (some of
// them set apart, wip.go), none when full.
func roomIn(cfg *routing.Config, state string, open []forge.Issue, full bool) int {
	if full {
		return 0
	}
	n := 0
	for _, is := range open {
		if st, ok := cfg.StateOf(is.Labels); ok && st.Name == state {
			n++
		}
	}
	return max(cfg.Limit(state)-n, 1)
}

// roomSaid is what a summary says of the issues room woke: "" for none.
func roomSaid(woken []int) string {
	if len(woken) == 0 {
		return ""
	}
	said := fmt.Sprintf("room: %d %s due:", len(woken), wording.Plural(len(woken), "issue", "issues"))
	for _, n := range woken {
		said += " #" + strconv.Itoa(n)
	}
	return said
}

// readyState is the state the product owner fills and the developer takes
// from: its limit, routing.wip, is the target the backlog run refills to.
const readyState = "ready"

// readyBelow says whether Ready holds fewer open issues the developer can
// take than its limit (strictly), counted as the gate into Ready counts
// them (pullable): the job that moved an issue out of it then starts the
// backlog run (#1549). Never with no limit on Ready (no target is known),
// nor with the product owner off the schedule line (no backlog run
// exists). n: the issues counted.
func readyBelow(cfg *routing.Config, b forge.Backlog, t *tally, open []forge.Issue) (below bool, n int, err error) {
	if !slices.Contains(cfg.Events["schedule"], "product-owner") {
		return false, 0, nil
	}
	limit := cfg.Limit(readyState)
	if limit <= 0 {
		return false, 0, nil
	}
	ready, _ := cfg.State(readyState)
	_, n, _, err = pullable(cfg, b, t, ready, open)
	return err == nil && n < limit, n, err
}
