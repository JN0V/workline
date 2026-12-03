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

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line"
	"github.com/JN0V/workline/internal/routing"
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
	// Branch: an answer's, the tester's Draft branch its run is started
	// on (workline-answer.yml's input), its run named for it.
	Branch string `json:"branch,omitempty"`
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
	// open: the open issues the reconcile read with Issues, for the
	// back-off; nil when unread.
	open []forge.Issue
}

// Options: the repository, its routing, the forge (nil: none), when now
// is; Issues: the reconcile's issues, rounds and answers listed each as
// its own job, in the place of the reconcile; Beat: the loop's beat, the
// back-off of a step whose run moved nothing (0: DefaultBeat).
type Options struct {
	Repo      string
	Config    *routing.Config
	Forge     forge.Forge
	ForgeSpec string
	Now       time.Time
	Issues    bool
	Beat      time.Duration
}

// job is a timed job's run: the name it is started under, the workflow it
// runs in on GitHub (other forges ignore it), and the older names a run
// of it was started under, read as its runs too.
type job struct {
	key, workflow string
	aliases       []string
}

var jobs = map[string]job{
	"reconcile": {"workline develop reconcile", "workline-develop.yml", []string{"workline develop heartbeat"}},
	// The gardening's runs before its run-name (#1761) have no name of
	// their own: read as the backlog's. Since, each is named by its job;
	// the nightly and the template's full Sunday run (the product owner
	// too) keep the backlog too (#1765); only a succeeded one counts.
	"backlog": {"workline gardening backlog", "workline-gardening.yml", []string{"workline gardening", "workline gardening nightly", "workline gardening docs and backlog"}},
	"nightly": {"workline gardening nightly", "workline-gardening.yml", nil},
	"docs":    {"workline gardening docs", "workline-gardening.yml", []string{"workline gardening docs and backlog"}},
	"merge":   {"workline merge", "workline-merge.yml", nil},
	"sample":  {"workline sample", "workline-sample.yml", nil},
	"seeds":   {"workline test seeds", "test.yml", nil},
}

// backlogLookBack: how far back the last backlog run is looked for; past
// it, none before, and one is due.
const backlogLookBack = 24 * time.Hour

// heavy says whether a timed job is one of the heavy ones: every timed
// job but the reconcile and the backlog run, one a beat (oneABeat).
func heavy(name string) bool { return name != "reconcile" && name != "backlog" }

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
		if !from.IsZero() {
			need(j.workflow, from)
		}
		todo = append(todo, timed{tj.Name, t, from})
	}
	// With Issues, the issues' steps whose run ended a beat ago or less
	// are read in workline-develop.yml's runs since a step's longest run.
	if o.Issues {
		need(developWorkflow, o.Now.Add(-backOffLookBack))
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
				continue // said once, by runsOf or above
			}
			if t.name == "nightly" { // only a succeeded run counts (#1765)
				past = slices.DeleteFunc(slices.Clone(past), func(r forge.Run) bool { return !r.Success })
			}
			if run, ran := lastOf(past, j.names(), t.from); ran {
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
		names := []string{it.Key}
		if it.Job == "answer" && it.Branch != "" {
			names = append(names, answerRun+it.Branch)
		}
		if g, ok := goingAs(names); ok && it.Target != "" {
			r.Said = append(r.Said, fmt.Sprintf("%s %s: %q %s since %s", it.Job, it.Target, g.Name, g.Status, g.Started))
			return true
		}
		return false
	})
	if o.Issues {
		backOff(o, &r, runsOf)
	}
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
	last := "none"
	if runsErr != nil {
		last = "unread"
	} else if past, err := runsOf(j.workflow); err != nil {
		last = "unread"
	} else if run, ok := lastOf(slices.DeleteFunc(slices.Clone(past), func(r forge.Run) bool { return !r.Success }), j.names(), from); ok {
		last = run.Started + "/" + run.Updated
		if run.Updated == "" {
			last = run.Started + "/" + run.Started
		}
	}
	due, why, err := line.BacklogDue(o.Config, o.Repo, b, open, last)
	if err != nil {
		r.Unread = append(r.Unread, "backlog: "+forge.Said(err)+": not taken for read, the others checked")
	}
	if !due && why != "" {
		r.Said = append(r.Said, "backlog: "+why)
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
	res := line.Run(line.ReconcileEvent, engine.Options{Repo: o.Repo, Forge: o.ForgeSpec, AI: "none", NoApply: true,
		Inputs: map[string]string{line.ReconcileInput: "list"}})
	for _, f := range res.Findings {
		switch {
		case strings.HasSuffix(f.Rule, "-unread"):
			r.Unread = append(r.Unread, "reconcile: "+f.Where+": "+f.Message)
		case f.Rule == line.BudgetDosed:
			r.Said = append(r.Said, "reconcile: "+f.Message)
		}
	}
	roles := map[int]string{}
	if b, ok := o.Forge.(forge.Backlog); ok && o.Forge != nil && len(res.Due) > 0 {
		if open, err := b.Issues(); err == nil {
			r.open = open
			for _, is := range open {
				if _, name, _ := o.Config.Wakes(is.Labels, line.IssueEvent); name != "" {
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
			Why: "an objection waits on the tester's Draft " + a.Branch, Key: "workline answer !" + n, Branch: a.Branch})
	}
}

// developWorkflow is the workflow an issue's step runs in on GitHub;
// answerRun, the name an answer's run takes, its Draft's branch after
// it (workline-answer.yml's run-name).
const (
	developWorkflow = "workline-develop.yml"
	answerRun       = "workline answer "
)

// DefaultBeat is the loop's beat when WORKLINE_LOOP_BEAT_SECONDS is
// unset, as the loop's workflow defaults it (docs/tick.md).
const DefaultBeat = 180 * time.Second

// BackOff is how long a step whose run ended with its issue's state
// unchanged waits, from that run's end, before it is listed again: one
// beat of the loop, o.Beat, the loop's WORKLINE_LOOP_BEAT_SECONDS
// (#2444). Its run moved nothing; started again at once, it would move
// nothing again.
func BackOff(o Options) time.Duration {
	if o.Beat > 0 {
		return o.Beat
	}
	return DefaultBeat
}

// backOffLookBack: how far back an issue's step's runs are read, by
// their start: a step's longest run, its jobs' timeouts (2 h 30), and
// more.
const backOffLookBack = 3 * time.Hour

// backOff takes off the list each issue's step whose last run, named
// for it, ended under BackOff(o) ago with the issue's state label the same
// as when that run started: the label last set before the run started.
// A comment or an edit of the body is no move. What it cannot read (the
// runs, the issue's state or when it got it) backs nothing off: the step
// is listed, as before.
func backOff(o Options, r *Result, runsOf func(string) ([]forge.Run, error)) {
	if !slices.ContainsFunc(r.Items, func(it Item) bool { return it.Job == "develop" }) {
		return
	}
	past, err := runsOf(developWorkflow)
	if err != nil {
		return // said by runsOf
	}
	b, _ := o.Forge.(forge.Backlog)
	r.Items = slices.DeleteFunc(r.Items, func(it Item) bool {
		if it.Job != "develop" || b == nil || o.Config == nil {
			return false
		}
		n, err := strconv.Atoi(strings.TrimPrefix(it.Target, "#"))
		if err != nil {
			return false
		}
		var run forge.Run
		found := false
		for _, p := range past { // newest first
			if p.Name == it.Key && !p.Going() {
				run, found = p, true
				break
			}
		}
		if !found {
			return false
		}
		start, err1 := time.Parse(time.RFC3339, run.Started)
		end, err2 := time.Parse(time.RFC3339, run.Updated)
		if err1 != nil || err2 != nil {
			return false
		}
		until := end.Add(BackOff(o))
		if !o.Now.Before(until) {
			return false
		}
		i := slices.IndexFunc(r.open, func(is forge.Issue) bool { return is.ID == n })
		if i < 0 {
			return false
		}
		st, ok := o.Config.StateOf(r.open[i].Labels)
		if !ok {
			return false
		}
		tr, err := b.Trail(n, st.Label)
		if err != nil {
			r.Unread = append(r.Unread, fmt.Sprintf("develop %s: when it got %s: %s: not backed off", it.Target, st.Label, forge.Said(err)))
			return false
		}
		labeled, ok := parseWhen(tr.Labeled)
		if !ok || !labeled.Before(start) {
			return false // its state moved during its run or since, or unsaid
		}
		r.Said = append(r.Said, fmt.Sprintf("develop %s: its run %q ended at %s, its state %s unchanged: backed off until %s",
			it.Target, run.Name, run.Updated, st.Label, until.UTC().Format(time.RFC3339)))
		return true
	})
}

// parseWhen reads a forge's time, RFC 3339 or a day.
func parseWhen(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, true
	}
	return time.Time{}, false
}
