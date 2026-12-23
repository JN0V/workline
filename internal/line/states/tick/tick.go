// Package tick says which of the line's jobs are due now (ADR-0069 §2):
// read from the forge and the routing, no agent, nothing written. What
// runs the tick, a workflow, a pipeline or a timer, starts those and
// nothing else.
package tick

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// Item is one job due: Job, its name; Role, the role it runs, when one;
// Target, the issue (#n) or merge request (!n) it runs on; Why, in words;
// Key, the name its run is started under, the same from tick to tick: a
// run going by that name keeps it off the list.
type Item struct {
	Job    string `json:"job"`
	Role   string `json:"role,omitempty"`
	Target string `json:"target,omitempty"`
	Why    string `json:"why"`
	Key    string `json:"key"`
}

// Result is a tick's list, and what it did not list and why: a job going,
// or not due on its own rule (Said); a read that failed (Unread): never a
// job listed on a guess.
type Result struct {
	Items  []Item
	Said   []string
	Unread []string
	// Calls: the forge's API calls this tick sent (GitHub's); Free, those
	// answered 304 Not Modified, which cost no quota (#1762).
	Calls, Free int
	// Budget is the job token's quota as the forge said it, read once a
	// beat, the hold's reading too (#2611); nil when the forge said none
	// or its read failed, Unsaid then saying why.
	Budget *forge.Budget
	Unsaid string
	// read: the quota read this beat, failed when budgetErr.
	read      bool
	budgetErr error
}

// Options: the repository, its routing, the forge (nil: none), when now
// is; Issues: the reconcile's issues, rounds and answers listed each as
// its own job, in the place of the reconcile.
type Options struct {
	Repo      string
	Config    *routing.Config
	Forge     forge.Forge
	ForgeSpec string
	Now       time.Time
	Issues    bool
}

// job is a timed job's run: the name it is started under, the workflow it
// runs in on GitHub (other forges ignore it), and the older names a run
// of it was started under, read as its runs too.
type job struct {
	key, workflow string
	aliases       []string
}

var jobs = map[string]job{
	"reconcile": {"workline develop reconcile", "workline-develop.yml", nil},
	// The nightly and the template's full Sunday run (the product owner
	// too) keep the backlog too (#1765); only a succeeded one counts, and
	// one failed under the backlog's own key for a while (lastBacklog).
	"backlog": {"workline gardening backlog", "workline-gardening.yml", []string{"workline gardening nightly", "workline gardening docs and backlog"}},
	"nightly": {"workline gardening nightly", "workline-gardening.yml", nil},
	"docs":    {"workline gardening docs", "workline-gardening.yml", []string{"workline gardening docs and backlog"}},
	"merge":   {"workline merge", "workline-merge.yml", nil},
	"sample":  {"workline sample", "workline-sample.yml", nil},
	"seeds":   {"workline test seeds", "test.yml", nil},
}

// backlogLookBack: how far back the last backlog run is looked for; past
// it, none before, and one is due (a failed run: lastBacklog).
const backlogLookBack = 24 * time.Hour

// heavy says whether a timed job is one of the heavy ones: every timed
// job but the reconcile, the backlog run and the seeds, one a beat
// (oneABeat). The simulator's seeds start no agent and cost none of the
// job token's calls: they wait for no other job, and no job's run
// waiting on a person keeps them, nor a loop that starts only them.
func heavy(name string) bool { return name != "reconcile" && name != "backlog" && name != "seeds" }

// held says whether a timed job is held under forge.HoldUnder percent of
// the job token's quota (#2460): every heavy job but the merge, which
// merges what a person already accepted (#2534). The token's calls are
// the whole repository's; what is left goes to issue work and the merges,
// until the quota resets, the reconcile itself starting fewer steps
// (forge.Budget.Dose).
func held(name string) bool { return heavy(name) && name != "merge" }

// readBudget reads the job token's quota once a beat (forge.Budgeted:
// GitHub's rate_limit, at no cost to it; GitLab's RateLimit-* headers of
// an answer already read, none in a tick: docs/tick.md#the-hold), kept in
// r.Budget for the beat's quota line and the hold alike (#2611); read
// already, it reads nothing. A forge that says none, or a read that
// fails, leaves it nil, r.Unsaid saying why; a failed read is kept in
// r.budgetErr, for the hold to say.
func readBudget(o Options, r *Result) {
	if r.read {
		return
	}
	r.read = true
	bf, ok := o.Forge.(forge.Budgeted)
	if !ok || o.Forge == nil {
		r.Unsaid = "the forge says none"
		return
	}
	b, err := bf.Budget()
	if err != nil {
		r.Unsaid, r.budgetErr = forge.Said(err), err
		return
	}
	if b.Limit <= 0 {
		r.Unsaid = "the forge says none"
		return
	}
	r.Budget = &b
}

// budgetHold says why the held jobs are held, on the beat's one reading
// of the quota (readBudget): "" when they may start. A read that failed
// is said in Unread, and holds nothing.
func budgetHold(o Options, r *Result) string {
	readBudget(o, r)
	if err := r.budgetErr; err != nil {
		r.Unread = append(r.Unread, "the job token's quota (rate_limit): "+forge.Said(err)+": no timed job held")
		return ""
	}
	if r.Budget == nil || !r.Budget.Held() {
		return ""
	}
	b := r.Budget
	return fmt.Sprintf("held: the job token has %d of its %d %s calls left (%d%%), under %d%%; %s",
		b.Remaining, b.Limit, b.Resource, b.Share(), forge.HoldUnder, b.Resets())
}

// Quota is the beat's line saying the job token's quota (#2611): the
// calls left, the limit and the reset, or unknown and why.
func (r Result) Quota() string {
	if r.Budget == nil {
		why := r.Unsaid
		if why == "" {
			why = "the forge says none"
		}
		return "the job token's quota is unknown: " + why
	}
	b := r.Budget
	return fmt.Sprintf("the job token's quota: %d of its %d %s calls left (%d%%); %s",
		b.Remaining, b.Limit, b.Resource, b.Share(), b.Resets())
}

func (j job) names() []string { return append([]string{j.key}, j.aliases...) }

// Due lists the jobs due at o.Now, in routing.TimedJobs' order; of the
// timed jobs (all but the reconcile and the backlog), one a tick, the
// sample never beside another's run (#2459).
func Due(o Options) (r Result) {
	sent, free := forge.Calls()
	defer func() {
		now, nowFree := forge.Calls()
		r.Calls, r.Free = now-sent, nowFree-free
	}()
	runs, runsErr := forge.RunsOf(o.Forge)
	var going []forge.Run
	if runsErr == nil {
		going, runsErr = runs.RunsGoing()
	}
	if runsErr != nil {
		r.Unread = append(r.Unread, "the runs going: "+forge.Said(runsErr)+": no timed job listed on a guess")
	}
	goingAs := func(names []string) (forge.Run, bool) {
		for _, g := range going {
			if slices.Contains(names, g.Name) {
				return g, true
			}
		}
		return forge.Run{}, false
	}
	// Each workflow read once, as far back as its jobs need.
	since := map[string]time.Time{}
	need := func(wf string, t time.Time) {
		if s, ok := since[wf]; !ok || t.Before(s) {
			since[wf] = t
		}
	}
	type timed struct {
		name string
		routing.Timed
		from time.Time // runs started from then on count
	}
	var todo []timed
	_, reconcileSet := o.Config.Timed["reconcile"]
	for _, tj := range routing.TimedJobs {
		t := o.Config.Timing(tj.Name)
		if t.Off {
			continue
		}
		j := jobs[tj.Name]
		from := time.Time{}
		switch {
		case t.At != "":
			c, err := routing.ParseCron(t.At)
			last, ok := c.Last(o.Now)
			if err != nil || !ok {
				continue // checked when the routing was read; a 31 February never comes
			}
			from = last
		case t.Gap > 0:
			from = o.Now.Add(-time.Duration(t.Gap) * time.Minute)
		case tj.Name == "backlog":
			from = o.Now.Add(-backlogLookBack)
		}
		switch {
		case tj.Name == "reconcile" && t.Gap > 0:
			need(j.workflow, from.Add(-reconcileLongest)) // its gap runs from a run's end
		case !from.IsZero():
			need(j.workflow, from)
		}
		todo = append(todo, timed{tj.Name, t, from})
	}
	// The job token's quota, read once a beat before listing: the beat's
	// quota line, and the hold when a held job may be due.
	readBudget(o, &r)
	hold := ""
	if slices.ContainsFunc(todo, func(t timed) bool { return held(t.name) }) {
		hold = budgetHold(o, &r)
	}
	read := map[string][]forge.Run{}
	readErr := map[string]error{}
	runsOf := func(wf string) ([]forge.Run, error) {
		if runsErr != nil {
			return nil, runsErr
		}
		if _, ok := read[wf]; !ok && readErr[wf] == nil {
			read[wf], readErr[wf] = runs.RunsSince(wf, since[wf])
			if readErr[wf] != nil {
				r.Unread = append(r.Unread, wf+"'s runs: "+forge.Said(readErr[wf]))
			}
		}
		return read[wf], readErr[wf]
	}
	for _, t := range todo {
		j := jobs[t.name]
		if g, ok := goingAs(j.names()); ok {
			r.Said = append(r.Said, fmt.Sprintf("%s: %q %s since %s", t.name, g.Name, g.Status, g.Started))
			continue
		}
		switch {
		case t.name == "reconcile" && t.Gap == 0 && t.At == "":
			r.add(o, Item{Job: "reconcile", Why: "every tick", Key: j.key})
		case t.name == "backlog":
			if why, ok := backlog(o, &r, runsOf, j, t.from, runsErr); ok {
				r.Items = append(r.Items, Item{Job: "backlog", Role: "product-owner", Why: why, Key: j.key})
			}
		default:
			past, err := runsOf(j.workflow)
			if err != nil {
				if t.name == "reconcile" && !reconcileSet {
					// Its runs not read, the shipped gap cannot be kept: every
					// tick, as before it shipped, so a timer that runs the
					// reconcile itself does not stop in silence.
					r.add(o, Item{Job: "reconcile", Why: "every tick", Key: j.key})
				}
				continue // said once, by runsOf or above
			}
			if t.name == "nightly" { // only a succeeded run counts (#1765)
				past = slices.DeleteFunc(slices.Clone(past), func(r forge.Run) bool { return !r.Success })
			}
			last := lastOf
			if t.name == "reconcile" && t.Gap > 0 {
				last = endedSince
			}
			if run, ran := last(past, j.names(), t.from); ran {
				r.Said = append(r.Said, fmt.Sprintf("%s: ran at %s (%q), not due", t.name, run.Started, run.Name))
				continue
			}
			why := ""
			if t.At != "" {
				why = fmt.Sprintf("its time %s (%s) passed, no run since", t.from.UTC().Format("2006-01-02 15:04 UTC"), t.At)
			} else {
				why = fmt.Sprintf("no run in the last %d min (gap %d)", t.Gap, t.Gap)
			}
			if t.name == "reconcile" {
				r.add(o, Item{Job: "reconcile", Why: why, Key: j.key})
				continue
			}
			if hold != "" && held(t.name) {
				r.Said = append(r.Said, fmt.Sprintf("%s: due (%s), %s", t.name, why, hold))
				continue
			}
			r.Items = append(r.Items, Item{Job: t.name, Why: why, Key: j.key})
		}
	}
	r.Items = slices.DeleteFunc(r.Items, func(it Item) bool {
		if g, ok := goingAs([]string{it.Key}); ok && it.Target != "" {
			r.Said = append(r.Said, fmt.Sprintf("%s %s: %q %s since %s", it.Job, it.Target, g.Name, g.Status, g.Started))
			return true
		}
		return false
	})
	froms := map[string]time.Time{}
	for _, t := range todo {
		froms[t.name] = t.from
	}
	oneABeat(&r, goingAs, runsOf, froms)
	return r
}

// oneABeat keeps one timed job a beat (#2459): the loop's workflow starts
// exactly what the tick lists, adding no cap of its own (the tick's
// contract, docs/adr/0075-urgent-work-first-and-a-merge-queue-of-our-own.md),
// so the cap lives here, for every forge's runner. Of the heavy jobs listed, at most
// one stays, in routing.TimedJobs' order, the others said to wait for a
// later beat; one the job token's budget held was never listed and takes
// no beat. The sample, the costliest, alone: not listed while another
// heavy job's run is going, and none while the sample's is. A job whose
// last run since its time failed (the nightly, of which only a succeeded
// run counts) yields the beat to the next one due, else a nightly failing
// fast would take it each beat; it is listed when no other is due.
func oneABeat(r *Result, goingAs func([]string) (forge.Run, bool), runsOf func(string) ([]forge.Run, error), froms map[string]time.Time) {
	going := ""
	for _, tj := range routing.TimedJobs {
		if _, ok := goingAs(jobs[tj.Name].names()); ok && heavy(tj.Name) && (going == "" || tj.Name == "sample") {
			going = tj.Name
		}
	}
	timed := func(it Item) bool { return it.Target == "" && heavy(it.Job) }
	failed := map[string]forge.Run{}
	listed := ""
	for _, it := range r.Items {
		if !timed(it) || going == "sample" || (it.Job == "sample" && going != "") {
			continue
		}
		j := jobs[it.Job]
		if past, err := runsOf(j.workflow); err == nil {
			if run, ran := lastOf(past, j.names(), froms[it.Job]); ran && !run.Success {
				failed[it.Job] = run
				continue
			}
		}
		if listed == "" {
			listed = it.Job
		}
	}
	if listed == "" {
		for _, it := range r.Items {
			if _, ok := failed[it.Job]; ok && timed(it) {
				listed = it.Job
				break
			}
		}
	}
	r.Items = slices.DeleteFunc(r.Items, func(it Item) bool {
		switch {
		case !timed(it) || it.Job == listed:
			return false
		case going == "sample":
			r.Said = append(r.Said, it.Job+": waits for the sample to end")
		case it.Job == "sample" && going != "":
			r.Said = append(r.Said, "sample: waits for the "+going+" to end")
		default:
			if run, ok := failed[it.Job]; ok {
				r.Said = append(r.Said, fmt.Sprintf("%s: its run %q at %s failed; it yields the beat to %s, and waits for a later beat", it.Job, run.Name, run.Started, listed))
				return true
			}
			r.Said = append(r.Said, it.Job+": waits for a later beat")
		}
		return true
	})
}

// reconcileLongest bounds a reconcile run: the template's job times out
// at 120 minutes. Its gap runs from a run's end, so its runs are read
// from that much before the gap.
const reconcileLongest = 2 * time.Hour

// endedSince is the newest of runs named one of names that ended at from
// or after (its update; its start when none), and true; false when none.
func endedSince(runs []forge.Run, names []string, from time.Time) (forge.Run, bool) {
	for _, run := range runs {
		t, err := time.Parse(time.RFC3339, ended(run))
		if err == nil && !t.Before(from) && slices.Contains(names, run.Name) {
			return run, true
		}
	}
	return forge.Run{}, false
}

// lastOf is the newest of runs started under one of names at from or
// after.
func lastOf(runs []forge.Run, names []string, from time.Time) (forge.Run, bool) {
	for _, run := range runs {
		t, err := time.Parse(time.RFC3339, run.Started)
		if err == nil && !t.Before(from) && slices.Contains(names, run.Name) {
			return run, true
		}
	}
	return forge.Run{}, false
}

// backlog says why a backlog run is due, when it is, as line.BacklogDue
// reads it; an Urgent issue's labels unread: in Unread, the rest checked.
func backlog(o Options, r *Result, runsOf func(string) ([]forge.Run, error), j job, from time.Time, runsErr error) (string, bool) {
	b, ok := o.Forge.(forge.Backlog)
	if !ok || o.Forge == nil {
		r.Unread = append(r.Unread, "backlog: this forge lists no issues")
		return "", false
	}
	open, err := b.Issues()
	if err != nil {
		r.Unread = append(r.Unread, "backlog: the issues: "+forge.Said(err))
		return "", false
	}
	last, failed := "unread", (*failedBacklog)(nil)
	if runsErr == nil {
		if past, err := runsOf(j.workflow); err == nil {
			last, failed = lastBacklog(past, j, from, o.Now)
		}
	}
	due, why, err := states.BacklogDue(o.Config, o.Repo, b, open, last)
	if err != nil {
		r.Unread = append(r.Unread, "backlog: "+forge.Said(err)+": not taken for read, the others checked")
	}
	if !due && why != "" {
		r.Said = append(r.Said, "backlog: "+why)
	}
	if !due && failed != nil {
		// Said when that run is what holds it back; what this reads was
		// read just above, its errors said there.
		if held, _, _ := states.BacklogDue(o.Config, o.Repo, b, open, failed.without); held {
			r.Said = append(r.Said, failed.said)
		}
	}
	return why, due
}

// add lists the reconcile; with Issues, each issue's step, review round
// and answer it finds due, in its place, as its own job (line's
// reconcile, `--input reconcile=list`: no agent, nothing written).
func (r *Result) add(o Options, it Item) {
	if !o.Issues {
		r.Items = append(r.Items, it)
		return
	}
	res := states.Run(states.ReconcileEvent, runner.Options{Repo: o.Repo, Forge: o.ForgeSpec, AI: "none", NoApply: true,
		Inputs: map[string]string{states.ReconcileInput: "list"}})
	for _, f := range res.Findings {
		switch {
		case strings.HasSuffix(f.Rule, "-unread"):
			r.Unread = append(r.Unread, "reconcile: "+f.Where+": "+f.Message)
		case f.Rule == states.BudgetDosed:
			r.Said = append(r.Said, "reconcile: "+f.Message)
		}
	}
	roles := map[int]string{}
	if b, ok := o.Forge.(forge.Backlog); ok && o.Forge != nil && len(res.Due) > 0 {
		if open, err := b.Issues(); err == nil {
			for _, is := range open {
				if _, name, _ := o.Config.Wakes(is.Labels, states.IssueEvent); name != "" {
					roles[is.ID] = name
				}
			}
		}
	}
	for _, n := range res.Due {
		r.Items = append(r.Items, Item{Job: "develop", Role: roles[n], Target: "#" + strconv.Itoa(n),
			Why: "its state's step is due (reconcile)", Key: "workline develop #" + strconv.Itoa(n)})
	}
	for _, rv := range res.Reviews {
		n := strconv.Itoa(rv.ID)
		r.Items = append(r.Items, Item{Job: "round", Role: "developer", Target: "!" + n,
			Why: "a review round is due on " + rv.Branch, Key: "workline develop round !" + n})
	}
	for _, a := range res.Answers {
		n := strconv.Itoa(a.ID)
		r.Items = append(r.Items, Item{Job: "answer", Role: "tester", Target: "!" + n,
			Why: "an objection waits on the tester's Draft " + a.Branch, Key: "workline answer !" + n})
	}
}
