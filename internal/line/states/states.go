package states

// The line of states (ADR-0059, decision 8): an event naming an issue
// runs the role its state wakes, read from the routing's table by a pure
// function (routing.Config.Wakes), not every step of the event; once,
// for a state and body the line's record does not hold yet. The
// reconciler walks every open issue for a step due that no event
// started.

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/line/states/stall"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
)

// IssueEvent is the event naming one issue: its labelling on a forge, a
// state started by the step before (ADR-0059).
const IssueEvent = "issue"

// ReconcileEvent walks every open issue and starts the steps due
// (ADR-0059): hourly in CI, a command on a person's machine.
const ReconcileEvent = "reconcile"

// SameTick is how close two runs of one issue are to be the same tick:
// the second starts no step (ADR-0063, step 1; #1091). Unrelated to
// ErrorBackoff, which spaces the retries of a machine error.
const SameTick = time.Minute

// ReconcileInput, `list`, makes the reconciler, or the issue line, say
// the issues due and start none: a CI job then starts each one's own
// run.
const ReconcileInput = "reconcile"

// LastInput, `last`, is when the reconciler last ran, RFC 3339, as the CI
// keeps it: a gap past ReconcileLate is said in its summary, the
// forge's schedule being late or skipped (#789).
const LastInput = "last"

// ReconcileLate is the gap since the last reconcile said as late: twice
// the hour it is meant to run in (ADR-0059, decision 8).
const ReconcileLate = 2 * time.Hour

// openForge opens the forge a line reads issues from: the one given, else
// the project's; nil with none.
func openForge(o runner.Options) (forge.Forge, string, error) {
	spec := o.Forge
	if spec == "" {
		if cfg, err := role.LoadProjectConfig(o.Repo); err == nil {
			spec = cfg.Forge
		}
	}
	if spec == "" || spec == "none" {
		return nil, spec, errors.New("no forge to read the issues' states from; " + forge.Missing)
	}
	f, err := forge.Open(spec, o.Repo)
	return f, spec, err
}

// stateStep is one issue's step the line runs: the role its state wakes,
// and the record it writes once that ran.
type stateStep struct {
	role  string
	next  string
	write StateWrite
	// inputs are given the role besides the run's: what is new on a
	// blocked issue it reads again (revisit.go).
	inputs map[string]string
	// from: the state it runs in; since: how long it has waited to run,
	// the reconciler's order (ADR-0059, amended 2026-11-03); rec: its
	// record as read, kept when it waits for room after all.
	from  routing.State
	since time.Time
	rec   Record
	// tier: its issue's size tier, given every run on it (ADR-0064, §3).
	tier string
	// backstop reads its issue's backstop once, for the check after its
	// run (backstop.go); nil when none was set up.
	backstop func() (backstop, error)
	// ai: the agent the step runs with, in the place of the run's: "none"
	// when its act takes no judgement (cleanReview); "" for the run's.
	ai string
	// parent: a parent's step, its parts told (parent.go): no move to
	// ready expected of it.
	parent bool
	// first: a role run before it on the same issue, with no agent, given
	// firstInputs: the tester proving a bug's parent's symptom before the
	// product owner reads its closing (#1212). Its outcome moves nothing:
	// what it found is its comment on the issue.
	first       string
	firstInputs map[string]string
	// weigh: the product owner asked to weigh what crossed on the issue
	// (weigh.go): its answer kept in the record, nothing else of its run
	// read as the issue's step.
	weigh bool
	// judged: its next state at its WIP number, the product owner judged
	// it goes now: no count of the run holds it after.
	judged bool
	// judge: why the issue is at max-hops (decide.go), the product owner
	// woken first to weigh it (hopsJudged); "" for none.
	judge string
}

// never is a step's since when how long it waited is not known: a re-try
// in its state on a record from before the line kept its last run.
var never = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// waitedSince is how long the step of state s on an issue has waited to
// run: the first step in its state, since the state's label was put on
// (labeled; unknown, the oldest); a step due again in the same state,
// since its last run (rec.Ran; unknown, never: after the others).
func waitedSince(s routing.State, rec Record, had bool, labeled string) time.Time {
	if had && rec.State == s.Name {
		if t, err := time.Parse(time.RFC3339, rec.Ran); err == nil {
			return t
		}
		return never
	}
	t, _ := time.Parse(time.RFC3339, labeled)
	return t
}

// stateOf reads where issue is on the line and whether its step is due:
// the step to run, else nil, what the line says of it added to res. A
// step past the cap is not run: the issue is to be blocked (write); nor
// one whose next state is full: it waits (write, once). open: the open
// issues, listed at first need. A stale issue goes back to refine
// first (write, stale.go), whatever its state wakes. A blocked one is
// read again by the product owner when there is news on it (revisit.go).
// A ready one without its tests goes to them (write, wip.go), whether
// the developer was woken on it already or not. t: what the limits are
// counted from besides the open issues, kept for the run. A step whose
// issue reached its backstop is not run: the issue waits for a person
// (backstop.go).
func stateOf(res *Result, cfg *routing.Config, b forge.Backlog, is forge.Issue, open *[]forge.Issue, x *scopeIndex, t *tally) (*stateStep, *StateWrite, error) {
	before := len(res.Findings)
	st, w, err := stepOf(res, cfg, b, is, open, x, t)
	if err == nil && st == nil && w == nil {
		w = still(res, cfg, b, is, open, t, res.Findings[before:])
	}
	if err != nil || st == nil {
		return st, w, err
	}
	st, w, err = backstopped(res, cfg, b, is, open, t, st)
	if st == nil {
		// Not run after all: its wake is not said.
		where := fmt.Sprintf("#%d", is.ID)
		res.Findings = append(res.Findings[:before], slices.DeleteFunc(slices.Clone(res.Findings[before:]), func(f verdict.Finding) bool {
			return f.Where == where && (f.Rule == "state-wakes" || f.Rule == "state-revisit")
		})...)
	}
	return st, w, err
}

// stillMax is how many issues one pass calls on, those still for longest: the next passes say the rest.
const stillMax = 3

// still is the call on accepted work, nothing due on it, that nothing moved nor called a person for in
// routing.stalled-hours (ADR-0068, section 8): nil for any other. said: what the line just said of it.
func still(res *Result, cfg *routing.Config, b forge.Backlog, is forge.Issue, open *[]forge.Issue, t *tally, said []verdict.Finding) *StateWrite {
	s, _ := cfg.StateOf(is.Labels)
	if cfg.Stalled() == 0 || len(said) == 0 || rests(res, is, s, said[len(said)-1].Rule) {
		return nil
	}
	rec, _, _, _, notes, err := readRecordAll(b, is.ID)
	closed, err2 := closedBlockers(b, &is, open)
	mr, moved, err3 := movedOn(b, t, is.ID, s.Label)
	waitsFor := said[len(said)-1].Message
	if err := cmp.Or(err, err2, err3); err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unread", Level: "warn", Where: fmt.Sprintf("#%d", is.ID), Message: "whether it stands still: " + forge.Said(err)})
		if errors.Is(err, forge.ErrUnreachable) && !forge.Refused(err) {
			return nil // not answered: the next pass reads it; refused, no pass will: the call says it
		}
		waitsFor += "; not read, to mend first: " + forge.Said(err)
	}
	at, called := lastMove(slices.Concat(notes, moved, []forge.Note{{Created: rec.Ran}}))
	passed := rec.Unheld == "" && slices.ContainsFunc(forge.Bodies(notes), devmark.PassedForOverlap)
	waits := passed || rec.Waits != "" || len(closed) < len(record.Blockers(is))
	early := clock().Sub(at) < time.Duration(cfg.Stalled())*time.Hour
	if called || waits || early || mr != nil && roundDue(res, b.(forge.Forge), t.repo, *mr) {
		return nil
	}
	call := fmt.Sprintf("Nothing has moved on this issue since %s, and nobody was called for it (`routing.stalled-hours`: %d).\n\nWhat it waits for, as far as the engine knows: %s.\n\nTo start it again: %s.",
		day(at), cfg.Stalled(), waitsFor, restart(b.(forge.Forge), t.repo, is, s, notes, mr, moved))
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: fmt.Sprintf("#%d", is.ID), Message: call})
	return &StateWrite{Issue: is.ID, Still: at.UTC().Format(time.RFC3339), Seen: "stands still: a person is called", Call: call}
}

// rests says whether is, in state s, waits by design: a person was told, has yet to say yes, or took
// it; a time the line acts at is set; or rule says what else it waits for.
func rests(res *Result, is forge.Issue, s routing.State, rule string) bool {
	told := s.Name == BlockedState || record.Parked(is) || slices.Contains(is.Labels, record.LabelNeedsRepro)
	asked := s.Name == refineState && !record.Accepted(is)
	taken := s.Role == developerRole && len(is.Assignees) > 0
	timed := slices.Contains(res.Waiting, is.ID)
	return told || asked || taken || timed || slices.Contains([]string{"state-wakes-none", "state-parent-waits"}, rule)
}

// movedOn is the open pull request that closes issue id, nil when none, and what moved there.
func movedOn(b forge.Backlog, t *tally, id int, label string) (*forge.MergeRequest, []forge.Note, error) {
	err := t.mergeRequests(b, "what its pull request waits for")
	mr, ok := closedByMR(t, id)
	if err != nil || !ok {
		return nil, nil, err
	}
	moved, err := b.Notes(forge.Target{Kind: "merge-request", ID: mr.ID})
	trail, _ := b.Trail(id, label)
	made, _ := runner.Git(t.repo, nil, "log", "-1", "--first-parent", "--no-merges", "--format=%aI", branchHead(b.(forge.Forge), t.repo, mr)) // the change's own date: a rebuild keeps it; none when the clone lacks its branch, as a fork's
	return &mr, append(moved, forge.Note{Created: trail.Labeled}, forge.Note{Created: made}), err
}

// restart is the act that starts issue is, in state s, again: on mr, its pull request, when one is open.
func restart(f forge.Forge, repo string, is forge.Issue, s routing.State, notes []forge.Note, mr *forge.MergeRequest, moved []forge.Note) string {
	act := fmt.Sprintf("take its label `%s` off and put it back: its step runs again", s.Label)
	if s.Name == doingState {
		act = fmt.Sprintf("take its label `%s` off and put `%s` on: the developer takes it again", s.Label, record.LabelReady)
	}
	if noCodeWaits(is, forge.Bodies(notes)) != "" {
		act = "change its body, the developer passing over the one its agent wrote no code on; if that starts nothing, " + act
	}
	if mr == nil {
		return act
	}
	if m, err := devmark.ReadMerge(f, *mr); err != nil || m.Why != "" {
		return fmt.Sprintf("finish, merge or close its pull request %s yourself, no round of the developer being due there: %s; once closed, %s", forge.MergeRef(f, mr.ID), cmp.Or(m.Why, "its record was not read"), act)
	}
	push, stop := "", fmt.Sprintf("round-stopped head=%s base=%s", branchHead(f, repo, *mr), branchHead(f, repo, forge.MergeRequest{Branch: mr.Base}))
	if slices.ContainsFunc(moved, func(n forge.Note) bool { return strings.Contains(n.Body, stop) }) {
		push = fmt.Sprintf("push a commit to `%s`, its rounds having stopped on the same failure twice at this head, then ", mr.Branch)
	}
	return fmt.Sprintf("%scomment on its pull request %s what to do next, which the developer's next round reads; or, when it is ready, merge it", push, forge.MergeRef(f, mr.ID))
}

// lastMove is when the last of notes was written, and whether it called a person: the engine's other
// words move nothing; none dated, a person is taken for called.
func lastMove(notes []forge.Note) (at time.Time, called bool) {
	called = true
	for _, n := range notes {
		engine := strings.Contains(n.Body, engineMark)
		calls := engine && (strings.HasPrefix(n.Body, "@") || strings.Contains(n.Body, engineMark+"call="))
		if m, _ := record.Moment(n.Created); m.After(at) && (calls || !engine) {
			at, called = m, calls
		}
	}
	return at, called
}

// stepOf is stateOf, the backstop not checked.
func stepOf(res *Result, cfg *routing.Config, b forge.Backlog, is forge.Issue, open *[]forge.Issue, x *scopeIndex, t *tally) (*stateStep, *StateWrite, error) {
	if record.Tracking(is) {
		return nil, nil, nil // workline's own issue, its body the engine's: never a step of the line
	}
	where := fmt.Sprintf("#%d", is.ID)
	s, name, why := cfg.Wakes(is.Labels, IssueEvent)
	if st, w, err := stale(res, cfg, b, x, is, s); err != nil || st != nil || w != nil {
		return st, w, err
	}
	if _, on := cfg.StateOf(is.Labels); !on || (s.Name == BlockedState && name == "") {
		// A parent its state wakes nobody on: told as its parts close
		// (parent.go, #1208).
		if st, handled, err := parentStep(res, cfg, b, is, s, open); err != nil || handled {
			return st, nil, err
		}
	}
	if s.Name == BlockedState && name == "" {
		return revisit(res, cfg, b, is, open)
	}
	if step, w, done, err := claimStep(res, cfg, b, t, s, is); err != nil || done {
		return step, w, err
	}
	if name == "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-wakes-none", Level: "info", Where: where, Message: why})
		return nil, nil, nil
	}
	rec, had, spec, refused, notes, err := readRecordAll(b, is.ID)
	if err != nil {
		return nil, nil, err
	}
	comments := forge.Bodies(notes)
	oldRecordSaid(res, is.ID, comments)
	trail, err := b.Trail(is.ID, s.Label)
	if err != nil {
		return nil, nil, err
	}
	person, personKept := personReady(cfg, s, rec, had, refused, trail.Labeled)
	if !person {
		if w, held, err := retest(res, cfg, b, t, s, is, rec, had, trail.Labeled, comments); err != nil || held {
			return nil, w, err
		}
	}
	if s.Role == "tester" && slices.Contains(is.Labels, record.LabelNeedsRepro) {
		// A bug its tests did not show: its reporter's answer moves it,
		// with no agent; past the delay, the product owner weighs it
		// (ADR-0060, amended).
		if st, w, held, err := repro(res, cfg, b, t, s, is, rec, had, trail.Labeled, notes); err != nil || held {
			return st, w, err
		}
	}
	f := stepFacts{cfg: cfg, is: is, s: s, name: name, rec: rec, had: had, spec: spec, refused: refused,
		notes: notes, comments: comments, trail: trail, person: person, personKept: personKept, at: clock(),
		later: forgeAsks{cfg: cfg, b: b, t: t, s: s, is: is, notes: notes, comments: comments, open: open}}
	return decide(res, f)
}

// forgeAsks answers decide's asks (stepAsks) from the forge, with what
// stepOf read: the issue, its state, its comments, the run's tally and
// the open issues, listed at first need. Its copies are what stepOf
// read, not what decide may rewrite in its own facts.
type forgeAsks struct {
	cfg      *routing.Config
	b        forge.Backlog
	t        *tally
	s        routing.State
	is       forge.Issue
	notes    []forge.Note
	comments []string
	open     *[]forge.Issue
}

func (a forgeAsks) timedOut(rec Record) (key, said, waits string, err error) {
	key, said, waits, _, err = timedOut(a.b, a.t, a.is, a.notes, rec)
	return key, said, waits, err
}

func (a forgeAsks) freed(rec Record) (Record, string, error) {
	return freed(a.cfg, a.b, a.t, a.s, a.is, rec, a.comments, a.open)
}

func (a forgeAsks) parent(out *Result) (*stateStep, bool, error) {
	return parentStep(out, a.cfg, a.b, a.is, a.s, a.open)
}

func (a forgeAsks) round() (*forge.MergeRequest, error) { return roundOn(a.b, a.t, a.s, a.is.ID) }

func (a forgeAsks) room(since time.Time) (why, passed string, err error) {
	return waits(a.cfg, a.b, a.s, a.is, since, a.open, a.t)
}

func (a forgeAsks) woken(now Record) (Record, error) {
	return woken(a.cfg, a.b, a.t, a.s, a.is.ID, now, a.open)
}

// cleanReview says whether refine's step on issue is is due on the
// reviewer's review alone, one that found nothing important open on its
// text as it is, with nothing else for the product owner to read: the
// same state, body and labels as its last run (rec), no delay passed, no
// person's comment it has not read, every section there, its scenarios
// named and no test found impossible. Its act is the move to ready, which the product
// owner's run makes with no agent (#128).
func cleanReview(is forge.Issue, notes []forge.Note, rec, now Record, had bool) bool {
	if !had || rec.State != now.State || rec.Body != now.Body || rec.Labeled != now.Labeled ||
		!sameLabels(rec, now) || rec.Spec == now.Spec || now.Timeout != rec.Timeout || rec.Clean == now.Spec {
		return false
	}
	comments := forge.Bodies(notes)
	if _, cleared := record.SpecCleared(is, comments); !cleared || record.Readied(is) || record.Accepted(is) {
		return false
	}
	st, found, err := record.ReadState(comments, record.Keeper)
	if !found || err != nil || len(record.NotReady(is, st, false)) > 0 || record.NoTestStands(is, comments, record.Keeper) {
		return false
	}
	if unread, _ := record.ScenariosUnread(is, st); unread {
		// Its Validation in prose: the agent's, to rewrite or propose its
		// scenarios. No ready is held on it now: this spends an agent
		// call where the no-agent ready would do.
		return false
	}
	counted := len(record.Counted(notes, is))
	return counted <= record.Heard(st, counted)
}

// blocking is the record of an issue the line blocks, from state from:
// why, and since when. What the product owner read and was told stays as
// it was: a comment written since, or a closing, is news (revisit.go).
func blocking(r Record, from, why string, at time.Time) Record {
	r.State, r.From, r.Why = BlockedState, from, why
	r.Since = at.UTC().Format(time.RFC3339)
	return r
}

// readFailed ends res on an issue that could not be read.
func readFailed(res *Result, event, where string, err error) {
	res.Status = verdict.Block
	if errors.Is(err, forge.ErrUnreachable) {
		res.Status = verdict.BlockedExternal
	}
	res.Summary = fmt.Sprintf("%s: %s could not be read", event, where)
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unread", Where: where, Message: err.Error()})
}

// byState runs the step an event naming an issue wakes (ADR-0059): the
// role its state wakes, when the project routes it on issue and the
// record does not say it ran already; none, said.
func byState(res *Result, cfg *routing.Config, o runner.Options, event string, steps []string) *Result {
	where := fmt.Sprintf("#%d", o.Target.ID)
	f, spec, err := openForge(o)
	var b forge.Backlog
	if err == nil {
		var ok bool
		if b, ok = f.(forge.Backlog); !ok {
			err = errors.New("this forge lists no issues' comments: the line keeps no record there")
		}
	}
	var is *forge.Issue
	if err == nil {
		switch said, deferred := waitBudget(res, f, clock()); {
		case deferred: // its step stays due: the reconciler runs it after the reset (#804)
			res.Summary = fmt.Sprintf("%s: %s deferred: %s", event, where, said)
			return res
		case said != "":
			defer func() { res.Summary += "; " + said }()
		}
		is, err = f.Issue(o.Target.ID)
	}
	if err != nil {
		readFailed(res, event, where, err)
		return res
	}
	if is.Closed {
		res.Summary = fmt.Sprintf("%s: %s is closed: no state wakes a role", event, where)
		return res
	}
	t := newTallyFor(o)
	step, block, err := stateOf(res, cfg, b, *is, new([]forge.Issue), newScopeIndex(o.Repo), t)
	if err != nil {
		readFailed(res, event, where, err)
		return res
	}
	if mr, ok := t.rounds[o.Target.ID]; ok && step == nil && block == nil {
		byRound(res, cfg, f, spec, o, event, o.Target.ID, mr)
		return res
	}
	switch {
	case block != nil && o.Inputs[ReconcileInput] == "list":
		// Asked only: its own run blocks it, or says it waits, nothing
		// written here.
		res.Due = []int{o.Target.ID}
		why := "past its hop cap"
		switch res.Findings[len(res.Findings)-1].Rule { // stateOf's last word on it
		case "tests-refused":
			why = "to be blocked, its tests refused"
		case "machine-error-spent":
			why = "to be blocked, its runs failed past their tries"
		case "refine-capped":
			why = "to be blocked, left unrefined"
		case "not-reproduced":
			why = "to be blocked, not reproduced"
		case "repro-answered":
			why = "its reporter answered, to go back to refine"
		case "state-waits":
			why = cmp.Or(block.Seen, "to say it waits for room")
		case "state-stale":
			why = "stale, to go back to refine"
		case "state-stale-kept":
			why = "stale, to say it is left"
		case "state-blocked-seen":
			why = "seen blocked, the line's record to write"
		case "state-untested":
			why = "without its tests, to go to them"
		case "state-untested-kept":
			why = "without its tests, to say it is left"
		case "backstop-crossed":
			why = "to be blocked, at its backstop"
		case "backstop-waits":
			why = "blocked at its backstop, the line's record to write"
		case "state-acted":
			why = "nothing to run, the line's record to write"
		}
		res.Summary = fmt.Sprintf("%s: %s due, %s: not started (--input %s=list)", event, where, why, ReconcileInput)
	case block != nil && block.Stale != "":
		res.Summary = fmt.Sprintf("%s: %s back to refine: %s", event, where, block.Stale)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && block.Repro != "":
		res.Summary = fmt.Sprintf("%s: %s back to refine: %s", event, where, block.Repro)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && block.Kept != "":
		res.Summary = fmt.Sprintf("%s: %s stale, left: %s", event, where, block.Kept)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && block.Retest != "":
		res.Summary = fmt.Sprintf("%s: %s to its tests: %s", event, where, block.Retest)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && block.RetestKept != "":
		res.Summary = fmt.Sprintf("%s: %s without its tests, left: %s", event, where, block.RetestKept)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && cmp.Or(block.Waits, block.Claim) != "":
		res.Summary = fmt.Sprintf("%s: %s waits: %s", event, where, cmp.Or(block.Waits, block.Claim))
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil && block.Seen != "":
		res.Summary = fmt.Sprintf("%s: %s %s", event, where, block.Seen)
		keepState(res, cfg, f, spec, o, *block, "")
	case block != nil:
		res.Status = verdict.Pass
		res.Summary = fmt.Sprintf("%s: %s blocked: %s", event, where, block.Blocked)
		keepState(res, cfg, f, spec, o, *block, "")
	case step == nil:
		res.Summary = fmt.Sprintf("%s: %s wakes no role: %s", event, where, res.Findings[len(res.Findings)-1].Message)
	case !slices.Contains(steps, step.role):
		if step.weigh {
			weighSkipped(res, step)
		}
		res.Summary = fmt.Sprintf("%s: %s's step, the %s, left out by --input %s", event, where, step.role, SkipInput)
	case o.Inputs[ReconcileInput] == "list":
		// Asked only whether its step is due: the job that moved its state
		// starts the next run (ADR-0059, explicit chaining).
		res.Due = []int{o.Target.ID}
		res.Summary = fmt.Sprintf("%s: %s due, the %s: not started (--input %s=list)", event, where, step.role, ReconcileInput)
	default:
		runStateStep(res, cfg, f, spec, o, *step)
		res.Summary = fmt.Sprintf("%s: %s, the %s (%s)", event, where, step.role, res.Status)
	}
	return res
}

// runStateStep runs one issue's step, then keeps its record: never for a
// step an outside failure stopped, which the next event or reconciler
// runs again.
func runStateStep(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, st stateStep) {
	o.Role, o.Event = st.role, IssueEvent
	o.Target = &forge.Target{Kind: "issue", ID: st.write.Issue}
	if st.ai != "" {
		o.AI = st.ai // a step with no judgement: no reviewer chained after it either
	}
	if len(st.inputs) > 0 || st.tier != "" {
		in := maps.Clone(o.Inputs)
		if in == nil {
			in = map[string]string{}
		}
		maps.Copy(in, st.inputs)
		if st.tier != "" {
			in[inputname.SizeTierInput] = st.tier
		}
		o.Inputs = in
	}
	if st.first != "" {
		fo := o
		fo.Role, fo.AI = st.first, "none"
		in := maps.Clone(o.Inputs)
		if in == nil {
			in = map[string]string{}
		}
		maps.Copy(in, st.firstInputs)
		fo.Inputs = in
		if _, status := runRole(res, cfg, fo, 0); status == verdict.BlockedExternal {
			res.Status = worst(res.Status, status)
			return
		}
	}
	if p := st.write.Record.Person; p != "" && p != st.rec.Person && !o.NoApply {
		// A person's ready kept: said before the role runs, which reads it
		// in the record and takes the issue with no tester's Draft.
		if err := writeState(f, cfg, o.Repo, st.write, st.role); err != nil {
			res.Status = worst(res.Status, verdict.Block)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unwritten", Where: fmt.Sprintf("#%d", st.write.Issue), Message: err.Error()})
			return
		}
	}
	talk := st.write.Record.Talk
	if st.judge != "" || st.role == record.Keeper && st.ai != "none" {
		// The product owner's agent reads the comments in this step: as
		// they are before its run, one written during it is news.
		st.write.Record.Talk = talkHash(commentsOf(f, st.write.Issue))
	}
	before, steps, pend := len(res.Findings), len(res.Steps), len(res.Pending)
	first := steps // the step's runs, counted in its record (ADR-0064)
	if st.judge != "" {
		// At max-hops: the product owner weighs it first (judged.go).
		if unjudged(res, f, o, &st) {
			keepState(res, cfg, f, spec, o, st.write, st.role)
			return
		}
		if st.role == record.Keeper {
			o.Inputs = judgeInputs(st, o.Inputs) // its own run weighs it
		} else {
			on, js := hopsJudged(res, cfg, f, o, &st)
			if js == verdict.BlockedExternal {
				res.Status = worst(res.Status, js)
				return
			}
			if !on {
				keepRun(res, cfg, f, spec, o, &st, first, pend)
				return
			}
			steps = len(res.Steps)
		}
	}
	_, status := runRole(res, cfg, o, 0)
	out, given := outcomeOf(res.Steps[steps:], status), st.inputs[inputname.NeedsInput] != "" // given what it lacked on its input (#1157)
	if needsCode(out) && !given && status != verdict.BlockedExternal && sameState(f, cfg, st) {
		// Its agent named the code it lacked (ADR-0063, §5): Due at once,
		// given it — the role runs again, once, in this step.
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-given", Level: "info", Where: fmt.Sprintf("#%d", st.write.Issue),
			Message: fmt.Sprintf("the %s said it lacks code: run again at once, given %s", st.role, oneLine(out.Said))})
		in := maps.Clone(o.Inputs)
		if in == nil {
			in = map[string]string{}
		}
		in[inputname.NeedsInput] = oneLine(out.Said)
		o.Inputs = in
		steps = len(res.Steps)
		_, status = runRole(res, cfg, o, 0)
		out, given = outcomeOf(res.Steps[steps:], status), true
		if said := oneLine(out.Said); needsCode(out) && status != verdict.BlockedExternal && saysNew(in[inputname.NeedsInput], said) && sameState(f, cfg, st) {
			// Given what it named, it names other code, none of it given
			// yet: a folder's files led it to the file it needs (#1410).
			// Run again once more, given that; said again, it is blocked.
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-given", Level: "info", Where: fmt.Sprintf("#%d", st.write.Issue),
				Message: fmt.Sprintf("the %s said it lacks other code than it was given: run again at once, given %s", st.role, said)})
			in = maps.Clone(in)
			in[inputname.NeedsInput] += ", " + said // what led it there given still
			o.Inputs = in
			steps = len(res.Steps)
			_, status = runRole(res, cfg, o, 0)
			out = outcomeOf(res.Steps[steps:], status)
		}
	}
	res.Status = worst(res.Status, status)
	if status == verdict.BlockedExternal {
		return
	}
	if st.role == record.Keeper && unanswered(out, res.Findings[before:]).Machine() {
		st.write.Record.Talk = talk // its agent failed, or its answer did not read: no comment read
	}
	if st.weigh {
		// Asked to weigh what crossed: its answer is all the line reads
		// of its run, acted on at the issue's next step. Its agent failed,
		// or its answer did not read: the question stands (ADR-0063, I3).
		weighed(res, &st, res.Steps[steps:], unanswered(out, res.Findings[before:]))
		st.write.Record.Spent = spend(st.write.Record.Spent, res.Steps[first:])
		keepState(res, cfg, f, spec, o, st.write, st.role)
		return
	}
	// A machine error moves nothing (ADR-0063, I3): its count kept in the
	// record, said on the issue; the step runs again after the back-off,
	// within the budget. A run too big for its role, never retried, asks
	// the product owner (crossed). Code said lacking once it was given
	// waits for a person (needs-spent). Any other outcome starts them again.
	w, now := st.write.Record, clock().UTC()
	// ranOn keeps the input its run was on, the comments as its run left
	// them, with what its agent said it lacked there (#1157).
	ranOn := func(said string, times int, idle bool) {
		if w.State == BlockedState {
			return // a blocked issue read again: its news is its input
		}
		var comments []string
		if b, ok := f.(forge.Backlog); ok {
			comments, _ = b.Comments(forge.Target{Kind: "issue", ID: st.write.Issue})
		}
		given := w.Given
		if idle {
			// Its sources, named in this run from the code it was given,
			// are no news: read again, it gets that same code (#1875).
			given = givenNow(comments)
		}
		st.write.Record.Last = withLast(w.Last, st.role, &LastRun{State: w.State, Body: w.Body, Labels: w.Labels, Spec: w.Spec, Given: given,
			Talk: talkHash(comments), Said: said, Times: times, Idle: idle})
	}
	same := st.rec.State == w.State && st.rec.Body == w.Body && st.rec.Labeled == w.Labeled && sameLabels(st.rec, w) // the same input
	st.write.Record.Errors, st.write.Record.Needs = nil, nil
	// blockNow moves the issue to Blocked in this step, said at once.
	blockNow := func(rule, why string) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue), Message: why + ": moved to " + BlockedState})
		st.write.Record = blocking(st.write.Record, st.from.Name, why, clock())
		st.write.Blocked = why
	}
	if role := st.inputs[inputname.SizeInput]; role != "" && !out.Machine() {
		// Asked on a size, its agent failed or its answer did not read:
		// the role passes on it, the question unanswered (ADR-0063, I3).
		out = unanswered(out, res.Findings[before:])
	}
	switch {
	case out.Crossed():
		// Too big for its role (ADR-0064, step 3): never run again on the
		// same input, which crosses the same; the product owner asked first.
		crossed(&st, out, blockNow, sameState(f, cfg, st), cfg, func() { tierLabels(res, f, o.NoApply) })
	case out.Machine():
		prev := st.rec.Errors
		if !same {
			prev = nil
		}
		st.write.Record.Errors, st.write.Failed = prev.with(out, now), true
		if r := st.write.Record; r.State != st.rec.State && st.rec.Hops > 0 && r.Hops <= st.rec.Hops {
			// A machine error moves nothing, its count neither: the record
			// catching up with the labels is one hop more, not a count
			// started again as for progress.
			st.write.Record.Hops, st.write.Record.Reached = st.rec.Hops+1, st.rec.Reached
		}
		if role := st.inputs[inputname.SizeInput]; role != "" {
			// Its run answered nothing: the size question stands, asked
			// again after the back-off, within the budget (revisit).
			st.write.Record.SizeOf = role
		}
		if said := o.Inputs[inputname.NeedsInput]; said != "" {
			// Its run, given the code it named, failed: given it still at
			// its retry, never run again on the input it lacked it on
			// (#1875).
			st.write.Record.Needs = &Needs{Said: said, At: now.Format(time.RFC3339), Times: 1}
			// Its record says it lacked that code on this input: back
			// unchanged, it is given it again, not run on it bare (#2387).
			ranOn(said, 1, false)
		}
	case needsCode(out) && given:
		// Said lacking again once given it (ADR-0063, §5): Waiting on a
		// person, Blocked, in this step, said at once.
		ranOn(oneLine(out.Said), 2, false)
		blockNow("needs-spent", fmt.Sprintf("the %s said again it lacks code in its state %s, given what it named: %s; a person names the files it needs in a comment", st.role, st.from.Name, oneLine(out.Said)))
	case needsCode(out):
		n := &Needs{Said: oneLine(out.Said), At: now.Format(time.RFC3339), Times: 1}
		if same && st.rec.Needs != nil {
			n.Times = 2
		}
		st.write.Record.Needs = n
		ranOn(n.Said, n.Times, false)
	case st.role == record.Keeper && w.State == refineState:
		// Its read of refine: read again on the same input after a block,
		// it would get the same (#1157).
		// Given the code it named in this step and drafting nothing, or
		// on its first read in refine, the line's record holding no run of
		// it there: idle on the body it was woken on (#1875), so the issue
		// waits on its reporter, said, never parked with no status (#2779).
		first := st.rec.Last[st.role].State != refineState
		ranOn("", 0, status == verdict.Pass && w.State == refineState &&
			(leftAsFound(f, st.write.Issue, st.rec) || (given || first) && leftAsFound(f, st.write.Issue, w)))
	case w.Last[st.role].State == w.State:
		// It had what it needed on its state's input: nothing lacked now.
		st.write.Record.Last = withLast(w.Last, st.role, nil)
	}
	if st.judge != "" && st.role == record.Keeper && status == verdict.Pass && !out.Machine() {
		refineJudged(res, f, &st, res.Findings[before:]) // its own run weighed it at the guard
	}
	if st.role == record.Keeper {
		// Held for its spec review: said on the issue with the record,
		// not in the job's log alone (#840).
		where := fmt.Sprintf("#%d", st.write.Issue)
		for _, f := range res.Findings[before:] {
			if f.Rule == "spec-not-reviewed" && f.Where == where {
				st.write.Holds = f.Message
			}
		}
	}
	if st.role == record.Keeper && st.write.Record.State == refineState && status == verdict.Pass && st.ai == "" &&
		slices.Contains(cfg.Events[IssueEvent], record.SpecReviewer) {
		// The spec the product owner refined, read by the reviewer at
		// once, as the night's line does after it (#128): its review
		// written, the step is due again, the product owner reading it.
		o.Role = record.SpecReviewer
		_, rs := runRole(res, cfg, o, 0)
		res.Status = worst(res.Status, rs)
		if rs == verdict.BlockedExternal {
			return
		}
	}
	if st.ai == "none" && !st.parent && status == verdict.Pass && !movedToReady(res.Findings[before:], st.write.Issue) {
		// Its move to ready, with no agent, left undone (a check of the
		// product owner's held it): said, the review left unread, and the
		// agent reads it at the next run — never a silent park.
		st.write.Record.Spec, st.write.Record.Clean = st.rec.Spec, st.write.Record.Spec
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-ready-held", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue),
			Message: "the move to ready with no agent did not happen: the product owner's agent reads the review at the next run"})
	}
	keepRun(res, cfg, f, spec, o, &st, first, pend)
}

// keepRun keeps the record of st's step once its runs ended: the fresh
// tokens of its runs from res.Steps[first:], its backstop checked, its
// pending runs from res.Pending[pend:].
func keepRun(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, st *stateStep, first, pend int) {
	spentBefore := st.write.Record.Spent
	st.write.Record.Spent = spend(spentBefore, res.Steps[first:])
	for role, ns := range st.write.Record.Spent {
		if n := len(ns) - len(spentBefore[role]); n > 0 {
			if st.write.Own == nil {
				st.write.Own = map[string]int{}
			}
			st.write.Own[role] = n
		}
	}
	passed(res, f, cfg, st) // its run took the issue to its backstop: a person's (ADR-0064, §5)
	st.write.Runs = slices.Clone(res.Pending[pend:])
	st.write.After = true // its body and labels as its run left them (ADR-0063, §3)
	st.write.Parent = st.parent
	if st.role == record.Keeper {
		st.write.Wait = waitWord(newTallyFor(o).askWait()) // what waits on a person after it, said with its day (#1195)
	}
	keepState(res, cfg, f, spec, o, st.write, st.role)
}

// keepState writes w at once, or leaves it to `workline apply --line`
// when the line judges with no write token.
func keepState(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, w StateWrite, role string) {
	if res.Woke == nil {
		res.Woke = map[int]string{}
	}
	res.Woke[w.Issue] = role
	if o.NoApply {
		res.States = append(res.States, w)
		res.Forge = spec
		return
	}
	if err := writeState(f, cfg, o.Repo, w, role); err != nil {
		res.Status = worst(res.Status, verdict.Block)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unwritten", Where: fmt.Sprintf("#%d", w.Issue), Message: err.Error()})
	}
}

// reconcile walks every open issue, in the backlog's order, and starts
// the steps due, up to reconcile-max a run, the one waiting longest
// first (room.go): a safety net for an event lost, never the driver. With `--input reconcile=list`, it says them
// and starts none (Result.Due), for a CI job starting each one's run.
func reconcile(res *Result, cfg *routing.Config, o runner.Options) *Result {
	f, spec, err := openForge(o)
	b, ok := f.(forge.Backlog)
	if err == nil && !ok {
		err = errors.New("this forge lists no issues: nothing to reconcile")
	}
	if err != nil {
		readFailed(res, ReconcileEvent, "issues", err)
		return res
	}
	said, deferred, budget := waitBudgetRead(res, f, clock())
	switch {
	case deferred: // the next hour's reconcile, after the reset (#804)
		res.Summary = fmt.Sprintf("%s: deferred: %s", ReconcileEvent, said)
		lateSaid(res, o.Inputs[LastInput], clock())
		return res
	case said != "":
		defer func() { res.Summary += "; " + said }()
	}
	list := o.Inputs[ReconcileInput] == "list"
	if list && o.Inputs[RoomInput] == "true" { // the steps room woke alone, for the job that freed it (room.go)
		res.Summary = ReconcileEvent + ": " + cmp.Or(roomSaid(roomDue(res, cfg, o)), "no issue waiting for room has it now")
		return res
	}
	// The runs the API quota killed, run again once after its reset (#2511).
	switch rerun := o.Inputs[RerunInput]; {
	case rerun == "only":
		res.Summary = ReconcileEvent + ": " + cmp.Or(quotaReruns(res, f, b, clock(), budget), "no run of the line the API quota killed to run again")
		return res
	case !list || rerun == "true":
		if said := quotaReruns(res, f, b, clock(), budget); said != "" {
			defer func() { res.Summary += "; " + said }()
		}
	}
	issues, err := b.Issues()
	if err != nil {
		readFailed(res, ReconcileEvent, "issues", err)
		return res
	}
	record.Order(issues)
	cfg = doseBudget(res, cfg, f)
	skip := strings.Split(o.Inputs[SkipInput], ",")
	started, quiet, stales := 0, 0, 0
	x, t := newScopeIndex(o.Repo), newTallyFor(o)
	t.say = !list
	type retested struct {
		at    int // in issues
		write StateWrite
	}
	var retests []retested
	var dues []dueStep
	var stills []StateWrite
	revisited, _ := revisits(cfg)
	if t.say {
		testerBlocksSaid(res, b, t) // every open pull request, claimed issue or not (#1502)
	}
	for i, is := range issues {
		s, name, _ := cfg.Wakes(is.Labels, IssueEvent)
		if revisited && s.Name == BlockedState && name == "" {
			name = record.Keeper // read again when there is news (revisit.go)
		}
		if name == "" && len(record.Parts(is)) > 0 && slices.Contains(cfg.Events[IssueEvent], record.Keeper) {
			name = record.Keeper // a parent, told as its parts close (parent.go)
		}
		left := name == "" || o.Inputs[SkipInput] != "" && slices.Contains(skip, name)
		if name == "" && claimed(cfg, is) {
			left = false // a claim, its pull request or none: read, never silent (claimwait.go)
		}
		if left && cfg.StaleDays(s.Name) == 0 {
			continue // no step of this project's, or left out: said by `route issue`, not by every reconcile
		}
		where := fmt.Sprintf("#%d", is.ID)
		var step *stateStep
		var block *StateWrite
		var err error
		if left { // its staleness alone checked
			step, block, err = stale(res, cfg, b, x, is, s)
		} else {
			step, block, err = stateOf(res, cfg, b, is, &issues, x, t)
		}
		if errors.Is(err, forge.ErrUnreachable) {
			readFailed(res, ReconcileEvent, where, err)
			return res
		}
		if err != nil { // that issue alone: the others are still walked
			res.Status = worst(res.Status, verdict.Block)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unread", Where: where, Message: err.Error()})
			continue
		}
		if step != nil && step.weigh && leftOut(o, step.role) {
			// Its question is the product owner's, left out of this run:
			// not asked, as the event path refuses it.
			weighSkipped(res, step)
			step = nil
		}
		if step == nil && block == nil {
			if !left {
				quiet++
			}
			continue
		}
		if block != nil && block.Stale != "" {
			anticipate(cfg, &issues[i], refineState) // out of its state's count for the steps after it
		}
		if block != nil && block.Retest != "" {
			retests = append(retests, retested{i, *block})
			continue
		}
		if block != nil && block.Still != "" {
			stills = append(stills, *block)
			continue
		}
		if block != nil && (block.Waits != "" || block.Claim != "" || block.Stale != "" || block.Kept != "" || block.Seen != "" || block.RetestKept != "" || block.Repro != "") { // no agent, no step: outside reconcile-max
			if list {
				res.Due = append(res.Due, is.ID)
				res.NoAgent = append(res.NoAgent, is.ID)
			} else {
				keepState(res, cfg, f, spec, o, *block, "")
			}
			if block.Stale != "" && !list {
				stales++
			}
			continue
		}
		dues = append(dues, dueStep{i, step, block})
	}
	// The review rounds due first in reconcile-max, before any issue's
	// step: the work under way finishes before new work starts (#2588).
	// An issue its round's backstop blocks is listed where it was, after
	// the issues' steps.
	n := len(res.Due)
	rounds := roundsDue(res, cfg, f, spec, o, &started)
	stopped := slices.Clone(res.Due[n:])
	res.Due = res.Due[:n]
	startDue(res, cfg, f, spec, o, b, issues, dues, t, &started, list)
	// A move to its tests asks no agent, but wakes the tester at once:
	// counted in reconcile-max after the rounds and the steps due, the ready issues from
	// before the line go to their tests a few a run, never a flood of
	// agent calls, never ahead of an issue whose step is due.
	for _, r := range retests {
		if started >= cfg.ReconcileMax {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-left", Level: "info", Where: fmt.Sprintf("#%d", r.write.Issue),
				Message: fmt.Sprintf("to go to its tests, past reconcile-max (%d) this run: the next run moves it", cfg.ReconcileMax)})
			continue
		}
		started++
		if s, ok := cfg.StateOf(issues[r.at].Labels); ok {
			if to, ok := testsState(cfg, s); ok {
				anticipate(cfg, &issues[r.at], to.Name)
			}
		}
		if list {
			res.Due = append(res.Due, r.write.Issue)
			res.NoAgent = append(res.NoAgent, r.write.Issue)
		} else {
			keepState(res, cfg, f, spec, o, r.write, "")
		}
	}
	slices.SortFunc(stills, func(x, y StateWrite) int { return strings.Compare(x.Still, y.Still) })
	for _, w := range stills[:min(len(stills), stillMax)] {
		if list {
			stopped = append(stopped, w.Issue)
		} else {
			keepState(res, cfg, f, spec, o, w, "")
		}
	}
	res.Due = append(res.Due, stopped...)
	res.NoAgent = append(res.NoAgent, stopped...)
	issued := started
	started -= len(rounds)                             // the issues' alone, said below
	lines := localLines(res, cfg, f, spec, o, &issued) // a forge kept here: no job reviews a push (#1324)
	answers := localAnswers(res, cfg, f, o, &issued)   // nor answers an objection on a Draft (#1265)
	restored := checksBack(res, f, o)                  // a head the opened event missed (#1719)
	switch {
	case list:
		res.Summary = fmt.Sprintf("%s: %d %s due:", ReconcileEvent, len(res.Due), wording.Plural(len(res.Due), "issue", "issues"))
		for _, n := range res.Due {
			res.Summary += " #" + strconv.Itoa(n)
		}
		res.Reviews = rounds
		res.Answers = answersDue(res, cfg, f, o)
	case started == 0 && lines == 0 && answers == 0 && len(rounds) == 0:
		res.Summary = fmt.Sprintf("%s: nothing due (%d %s on the line acted on already)", ReconcileEvent, quiet, wording.Plural(quiet, "issue", "issues"))
	case started == 0:
		res.Summary = fmt.Sprintf("%s: no issue's step due (%s)", ReconcileEvent, res.Status)
	default:
		res.Summary = fmt.Sprintf("%s: %d %s due, %s run (%s)", ReconcileEvent, started, wording.Plural(started, "issue", "issues"), wording.Plural(started, "its step", "their steps"), res.Status)
	}
	if restored > 0 {
		res.Summary += fmt.Sprintf("; %d merge-request %s with no checks brought up to date with its base", restored, wording.Plural(restored, "head", "heads"))
	}
	if stales > 0 {
		res.Summary += fmt.Sprintf("; %d stale %s back to refine", stales, wording.Plural(stales, "issue", "issues"))
	}
	if lines > 0 {
		res.Summary += fmt.Sprintf("; %d merge-request %s run on a new head", lines, wording.Plural(lines, "line", "lines"))
	}
	if answers > 0 {
		res.Summary += fmt.Sprintf("; %d %s on its objections", answers, wording.Plural(answers, "Draft answered", "Drafts answered"))
	}
	if len(rounds) > 0 {
		said := "due"
		if runsHere(f, o) {
			said = "due, run"
		}
		res.Summary += fmt.Sprintf("; %d review %s %s:", len(rounds), wording.Plural(len(rounds), "round", "rounds"), said)
		for _, r := range rounds {
			res.Summary += fmt.Sprintf(" merge request %d", r.ID)
		}
	}
	if len(res.Answers) > 0 {
		res.Summary += fmt.Sprintf("; %d tester's %s an objection waits on:", len(res.Answers), wording.Plural(len(res.Answers), "Draft", "Drafts"))
		for _, a := range res.Answers {
			res.Summary += fmt.Sprintf(" merge request %d", a.ID)
		}
	}
	if said := stalledSaid(f, o, cfg); said != "" {
		res.Summary += "; " + said
	}
	lateSaid(res, o.Inputs[LastInput], clock())
	return res
}

// stalledSaid lists the developer's pull requests whose head has not
// moved for routing.stalled-hours, their verdict not a pass: its age and
// the verdict's step (ADR-0068, section 8). Read with no agent. What the
// forge did not give is said "not read", never dropped.
func stalledSaid(f forge.Forge, o runner.Options, cfg *routing.Config) string {
	prs, notRead, err := stall.Read(o.Repo, f, devmark.Branch, cfg.Stalled())
	if err != nil {
		return "the stalled pull requests not read: " + forge.Said(err)
	}
	var said []string
	if len(prs) > 0 {
		var parts []string
		for _, p := range prs {
			parts = append(parts, p.Said(f))
		}
		said = append(said, fmt.Sprintf("%d stalled pull %s: %s", len(prs), wording.Plural(len(prs), "request", "requests"), strings.Join(parts, "; ")))
	}
	for _, n := range notRead {
		said = append(said, "a stall not read: "+n)
	}
	return strings.Join(said, "; ")
}

// roundsDue are the developer's merge requests a review round is due on
// that no event started: the reviewer's verdict, a gate's report or a
// person's comment its last round did not read (ADR-0054, step 6). Read
// only where the project routes the developer; counted in reconcile-max
// first, before the issues' steps (started): a round due is work under
// way, finished before new work starts (#2588). In CI (list), its job starts each
// round's own run; on a forge kept in this clone, each is run here, in a
// worktree of its head (localRound); on another machine, each is said
// with its command: a round works on its branch, checked out.
func roundsDue(res *Result, cfg *routing.Config, f forge.Forge, spec string, o runner.Options, started *int) []Review {
	if !cfg.Runs("developer") {
		return nil
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "rounds-unread", Level: "warn", Where: "merge requests",
			Message: "the developer's pull requests not read, so no review round an event missed is started: " + forge.Said(err)})
		return nil
	}
	var due []Review
	for _, mr := range mrs {
		if !strings.HasPrefix(mr.Branch, devmark.Branch) {
			continue
		}
		if !roundDue(res, f, o.Repo, mr) {
			continue
		}
		if stop, w := roundStopped(res, f, cfg, o.Repo, mr); stop {
			// Its issue at its backstop (ADR-0064, §5): no round, the
			// issue blocked — by its own run, in CI, with no agent.
			switch {
			case w != nil && o.Inputs[ReconcileInput] == "list":
				res.Due = append(res.Due, w.Issue)
			case w != nil:
				keepState(res, cfg, f, spec, o, *w, "")
			}
			continue
		}
		roundWakes(res, mr)
		if *started >= cfg.ReconcileMax {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-left", Level: "info", Where: fmt.Sprintf("merge request %d", mr.ID),
				Message: fmt.Sprintf("a review round due, past reconcile-max (%d) this run: the next run starts it", cfg.ReconcileMax)})
			continue
		}
		*started++
		due = append(due, Review{ID: mr.ID, Branch: mr.Branch})
		switch {
		case runsHere(f, o): // no job starts it: run here, apart from the checkout (#1324)
			localRound(res, cfg, o, mr)
		case o.Inputs[ReconcileInput] != "list":
			roundSaid(res, mr)
		}
	}
	return due
}

// lateSaid adds to res how late this reconcile is, when the last one, at
// last (RFC 3339), was over ReconcileLate ago: a step an event missed
// waited that long (#789). Nothing when last is empty or unreadable.
func lateSaid(res *Result, last string, now time.Time) {
	t, err := time.Parse(time.RFC3339, last)
	if err != nil {
		return
	}
	gap := now.Sub(t)
	if gap <= ReconcileLate {
		return
	}
	said := fmt.Sprintf("%d h %02d min since the last reconcile (%s), over %d h: a step an event missed waited that long",
		int(gap.Hours()), int(gap.Minutes())%60, t.UTC().Format("2006-01-02 15:04 UTC"), int(ReconcileLate.Hours()))
	res.Summary += "; late: " + said
	res.Findings = append(res.Findings, verdict.Finding{Rule: "reconcile-late", Level: "warn", Message: said})
}

// movedToReady says whether a step's findings say it moved issue id to
// ready.
func movedToReady(findings []verdict.Finding, id int) bool {
	where := fmt.Sprintf("#%d", id)
	return slices.ContainsFunc(findings, func(f verdict.Finding) bool {
		return f.Where == where && strings.HasPrefix(f.Rule, "done") && strings.Contains(f.Message, "to ready")
	})
}

// ranWithin says whether the line's last run on an issue (rec.Ran) was
// less than d ago: the same reconcile, or an event right after. What the
// run left unread waits for the next tick, never a third call on the same
// input at once (#1090).
func ranWithin(rec Record, d time.Duration, at time.Time) bool {
	t, err := time.Parse(time.RFC3339, rec.Ran)
	return err == nil && at.UTC().Sub(t) < d
}

// leftAsFound says whether the issue of record w has the body w was woken
// on still: the run drafted nothing in it (#1800).
func leftAsFound(f forge.Forge, id int, w Record) bool {
	is, err := f.Issue(id)
	return err == nil && bodyHash(is.Body) == w.Body
}
