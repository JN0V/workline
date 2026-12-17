package states

// Room in the next state (ADR-0059, decision 9): a step that moves an
// issue into a state at its WIP limit does not start. It waits, said
// once on the issue in the line's comment, and the next event or
// reconcile starts it when room appears: the line pulls, it never pushes
// work onto a full state.
//
// A limit counts what its state's role can pull (ADR-0059, amended
// 2026-11-02): in the developer's state, an issue waiting for its tests
// or another issue is counted apart, and one without its tests goes to
// Tests by rule (retest).

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/runner/contract"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

const (
	developerRole = "developer"
	testerRole    = "tester"
)

// tally is what a run counts the limits from besides the open issues:
// the issues a tester's open Draft is for, and those a proof kind is
// recorded on, each read at first need and kept for the run; and those a
// step of the run moved into the state they are in, whose result stands
// for their tests, read before the step ran.
type tally struct {
	drafts map[int]bool // nil until read
	proofs map[int]bool // by issue, once read
	moved  map[int]bool
	// The open merge requests, and the repository's files, read at first
	// need: what says which claims hold which files (developer.Held).
	mrs     []forge.MergeRequest
	holding []forge.MergeRequest // mrs less those waiting only for a person's yes (#2589), read at first need
	holds   bool                 // holding read
	files   []string
	changed contract.Diffs // the held ones' changed files, each read once
	read    bool
	// The product owner's delay for a question (timeout.go), read once
	// from its role in rolesDir and the project in repo.
	rolesDir, repo string
	wait           *record.Delay
	hours          int // the developer's claim-hours, 0 until read (claimwait.go)
	// rounds: the developer's open merge request for each issue whose
	// step is its review round, not a new claim (round.go).
	rounds map[int]forge.MergeRequest
	// effort: the project's effort scheme read, once a run, for the
	// issues' backstops (backstop.go).
	effort bool
	// say: the reconcile writes what it finds on a pull request, not
	// listing (testerblock.go).
	say bool
}

func newTally() *tally { return &tally{proofs: map[int]bool{}, moved: map[int]bool{}} }

// drafted says whether a tester's Draft is open for issue id: the
// forge's open merge requests from the tester's branches, read once.
func (t *tally) drafted(b forge.Backlog, id int) (bool, error) {
	if t.drafts == nil {
		f, ok := b.(interface {
			OpenMergeRequests(prefix string) ([]string, error)
		})
		if !ok {
			return false, fmt.Errorf("this forge lists no merge requests: whether a ready issue's tests are written cannot be read")
		}
		branches, err := f.OpenMergeRequests(testmark.TestsBranch)
		if err != nil {
			return false, err
		}
		t.drafts = map[int]bool{}
		for _, br := range branches {
			t.drafts[testmark.BranchIssue(br)] = true // read as the developer reads it
		}
	}
	return t.drafts[id], nil
}

// held are the developer's claims in state doing that hold files, each
// its pull request's changed files (developer.Held): those an open merge
// request closes (#952); a claim whose agent wrote no code holds none,
// nor one whose pull request waits only for a person's yes (#2589).
// open: the open issues.
func (t *tally) held(b forge.Backlog, doing routing.State, open []forge.Issue) (map[int][]string, error) {
	if !slices.ContainsFunc(open, func(is forge.Issue) bool { return slices.Contains(is.Labels, doing.Label) }) {
		return nil, nil // no claim: nothing to read
	}
	if err := t.mergeRequests(b, "which claims hold code"); err != nil {
		return nil, err
	}
	if !t.holds {
		f, _ := b.(forge.Forge)
		t.holding, t.holds = devmark.Holding(f, t.mrs), true
	}
	return contract.BuiltinCode().Held(open, t.holding, doing.Label, nil, t.files, t.changed), nil
}

// mergeRequests reads the forge's open merge requests, and the
// repository's files, once a run; what names what they were read for.
func (t *tally) mergeRequests(b forge.Backlog, what string) error {
	if t.read {
		return nil
	}
	f, ok := b.(interface {
		ListMergeRequests() ([]forge.MergeRequest, error)
	})
	if !ok {
		return fmt.Errorf("this forge lists no merge requests: %s cannot be read", what)
	}
	mrs, err := f.ListMergeRequests()
	if err != nil {
		return err
	}
	t.mrs, t.read = mrs, true
	ff, _ := b.(forge.Forge)
	if t.repo != "" {
		t.files = contract.BuiltinCode().RepoFiles(t.repo)
		t.changed = contract.BuiltinCode().Changed(t.repo, ff != nil && forge.KeepsBranches(ff))
	}
	return nil
}

// proved says whether a proof kind is recorded on issue id in place of a
// Draft (ADR-0059, decision 4): from comments when given, else read.
func (t *tally) proved(b forge.Backlog, id int, comments []string) (bool, error) {
	if p, ok := t.proofs[id]; ok {
		return p, nil
	}
	if comments == nil {
		var err error
		if comments, err = b.Comments(forge.Target{Kind: "issue", ID: id}); err != nil {
			return false, err
		}
	}
	_, ok := testmark.ReadProof(comments)
	t.proofs[id] = ok
	return ok, nil
}

// testsFirst says whether an issue in state s waits for its acceptance
// tests before its role takes it, as the developer reads it: a state
// that needs them (`needs`), where the project routes the role of the
// state that writes them (the shipped ready, and the tester).
func testsFirst(cfg *routing.Config, s routing.State) bool {
	t, ok := cfg.State(s.Needs)
	return s.Needs != "" && ok && t.Role != "" && cfg.Runs(t.Role)
}

// untested says whether issue is, in state s, still waits for its tests:
// its Validation names scenarios, and neither a tester's open Draft nor
// a proof kind stands for them. comments: the issue's, when read already.
func untested(cfg *routing.Config, b forge.Backlog, t *tally, s routing.State, is forge.Issue, comments []string) (bool, error) {
	if !testsFirst(cfg, s) || t.moved[is.ID] || len(worktext.Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text)) == 0 {
		return false, nil
	}
	if ok, err := t.drafted(b, is.ID); err != nil || ok {
		return false, err
	}
	ok, err := t.proved(b, is.ID, comments)
	return !ok, err
}

// apart says why issue is, in state s, is not counted in its limit: what
// it waits on is no room after s, so its state's role cannot pull it;
// "" when it counts. An issue whose Scope overlaps a claim holding code
// waits on that claim, in the state after (#952). open: the open issues.
func apart(cfg *routing.Config, b forge.Backlog, t *tally, s routing.State, is forge.Issue, open []forge.Issue, isOpen map[int]bool) (string, error) {
	developer := s.Role == developerRole
	if developer && (len(record.Waiting(is, isOpen)) > 0 || len(record.Parts(is)) > 0) {
		return "it waits on another issue", nil
	}
	if u, err := untested(cfg, b, t, s, is, nil); err != nil || u {
		return "it waits for its tests", err
	}
	if !developer {
		return "", nil
	}
	if doing, ok := cfg.State(s.Next); ok && s.Next != "" {
		held, err := t.held(b, doing, open)
		if err != nil {
			return "", err
		}
		if n, p := contract.BuiltinCode().Overlapping(is, held, t.files); n != 0 {
			return devmark.OverlapWhy(n, p), nil
		}
	}
	return "", nil
}

// waits says why the step of issue is, in state s since then, waits: its
// next state at its limit; "" with room, no limit, or passed: is, priority
// 1, past a full Ready (docs/spec/routing.md). open, t: read once, kept.
func waits(cfg *routing.Config, b forge.Backlog, s routing.State, is forge.Issue, since time.Time, open *[]forge.Issue, t *tally) (why, passed string, err error) {
	limit := cfg.Limit(s.Next)
	if s.Next == "" || limit == 0 {
		return "", "", nil
	}
	if *open == nil {
		issues, err := b.Issues()
		if err != nil {
			return "", "", err
		}
		*open = issues
	}
	next, _ := cfg.State(s.Next)
	in, n, left, err := pullable(cfg, b, t, next, *open)
	if err != nil {
		return "", "", err
	}
	if n < limit {
		return "", "", nil
	}
	holds := fmt.Sprintf("%s holds %d open %s, its WIP number %d (routing.wip)", s.Next, n, wording.Plural(n, "issue", "issues"), limit)
	urgent := func(x forge.Issue) bool { return record.Priority(x) == 1 }
	pass := next.Role == developerRole && urgent(is) && !slices.ContainsFunc(in, urgent)
	for _, x := range *open { // one on its way there, its step not done (under way, from a run before too), waiting longer
		if st, ok := cfg.StateOf(x.Labels); pass && ok && st.Next == s.Next && x.ID != is.ID && urgent(x) {
			rec, had, _, _, err := readRecordSpec(b, x.ID)
			its, err2 := b.Trail(x.ID, st.Label)
			if err := cmp.Or(err, err2); err != nil {
				return "", "", err
			}
			pass = had && rec.State == st.Name && rec.Waits == "" || cmp.Or(waitedSince(st, rec, had, its.Labeled).Compare(since), cmp.Compare(x.ID, is.ID)) > 0
		}
	}
	if pass {
		return "", ": " + holds + ", its WIP number passed for an issue of priority " + scale.PriorityName(1) + ", one at a time", nil
	}
	if left > 0 {
		holds = fmt.Sprintf("%s holds %d open %s the %s can take, its WIP number %d (routing.wip), and %d waiting for %s tests, another issue or paths taken, not counted",
			s.Next, n, wording.Plural(n, "issue", "issues"), next.Role, limit, left, wording.Plural(left, "its", "their"))
	}
	return holds + roomSuffix(s), "", nil
}

// roomSuffix ends what waits says of a step waiting for room.
func roomSuffix(s routing.State) string {
	return fmt.Sprintf(": the %s starts when it has room", s.Role)
}

// wipFacts is what the product owner weighs on an issue whose step
// would move it into a state at its WIP number: holds, what that state
// holds against it (waits). Asked once for its stay in its state.
func wipFacts(s routing.State, is forge.Issue, labeled, holds string) weighFacts {
	crossed := fmt.Sprintf("its step would move it to %s, and %s", s.Next, holds)
	return weighFacts{key: "wip:" + s.Next + ":" + labeled, crossed: crossed,
		question: fmt.Sprintf("The line asks you on #%d: %s. The WIP number is a sign to weigh, not a wall: does this issue go to %s now — its priority, how current it is, what the issues already there are and when they will be taken — or wait for room? ", is.ID, crossed, s.Next) +
			weighAsk(fmt.Sprintf("it goes to %s now, past the number: the %s's step starts", s.Next, s.Role), fmt.Sprintf("it waits for room in %s: the %s's step starts when there is", s.Next, s.Role))}
}

// pullable is what state next holds against its limit: in, the open
// issues its label is on; n, those its role can pull; left, those set
// apart (apart). The count is refined only when the labelled reach the
// limit: its reads cost API calls. The gate into a state (waits) and the
// tick's backlog trigger (readyBelow) read this one count.
func pullable(cfg *routing.Config, b forge.Backlog, t *tally, next routing.State, open []forge.Issue) (in []forge.Issue, n, left int, err error) {
	isOpen := map[int]bool{}
	for _, is := range open {
		isOpen[is.ID] = true
		if st, ok := cfg.StateOf(is.Labels); ok && st.Name == next.Name {
			in = append(in, is)
		}
	}
	if len(in) >= cfg.Limit(next.Name) {
		for _, is := range in {
			why, err := apart(cfg, b, t, next, is, open, isOpen)
			if err != nil {
				return nil, 0, 0, err
			}
			if why != "" {
				left++
			}
		}
	}
	return in, len(in) - left, left, nil
}

// waiting is what stateOf returns for a step that waits: the line's
// comment to write, its record unchanged but for the state it waits on;
// nil when the comment says it already, once is enough.
func waiting(res *Result, s routing.State, why string, rec Record, where string, id int) *StateWrite {
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where,
		Message: fmt.Sprintf("its state, %s, waits to wake the %s: %s", s.Name, s.Role, why)})
	if rec.Waits == s.Next {
		return nil
	}
	rec.Waits = s.Next
	return &StateWrite{Issue: id, Record: rec, Waits: why}
}

// testsState is the state s needs (`needs`), whose role, the tester in
// the shipped table, writes an issue's tests: where a ready issue
// without them goes back; false when s needs none, or the project does
// not route that state's role on issue.
func testsState(cfg *routing.Config, s routing.State) (routing.State, bool) {
	t, ok := cfg.State(s.Needs)
	if s.Needs == "" || !ok || t.Role == "" {
		return routing.State{}, false
	}
	_, role, _ := cfg.Wakes([]string{t.Label}, IssueEvent)
	return t, role == t.Role
}

// retest checks issue is, in the developer's state s, for its tests: one
// still waiting for them goes to the tester's state, by rule, no agent —
// the step it skipped, not a judgement on its need. When a person put it
// back after the line's move, it is said once and left to them
// (ADR-0059, amended: a move undone is theirs to make again); said, its
// step is not run: the developer would only refuse it. held: false when
// its tests are there, the step then the state's as ever.
func retest(res *Result, cfg *routing.Config, b forge.Backlog, t *tally, s routing.State, is forge.Issue, rec Record, had bool, labeled string, comments []string) (w *StateWrite, held bool, err error) {
	to, ok := testsState(cfg, s)
	if !ok || !testsFirst(cfg, s) {
		return nil, false, nil
	}
	if u, err := untested(cfg, b, t, s, is, comments); err != nil || !u {
		return nil, false, err
	}
	where := fmt.Sprintf("#%d", is.ID)
	why := fmt.Sprintf("its %s names scenarios, and no tester's Draft nor proof kind stands for them: the %s does not take it before its tests",
		worktext.Name(worktext.Validation), s.Role)
	if had && rec.Retest == s.Name {
		if rec.RetestKept == labeled {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-untested-left", Level: "info", Where: where,
				Message: fmt.Sprintf("it waits for its tests, left to a person, who put %s back: the %s is not woken, nor is it counted in %s's WIP number", s.Label, s.Role, s.Name)})
			return nil, true, nil
		}
		why = fmt.Sprintf("a person put %s back after the line moved it to %s; %s", s.Label, to.Name, why)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-untested-kept", Level: "info", Where: where,
			Message: why + ": left as it is, not counted in " + s.Name + "'s WIP number"})
		rec.RetestKept = labeled
		return &StateWrite{Issue: is.ID, Record: rec, RetestKept: why}, true, nil
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-untested", Level: "warn", Where: where, Message: why + ": to " + to.Name})
	now := Record{State: s.Name, Body: bodyHash(is.Body), Labeled: labeled, Hops: rec.Hops, Judged: rec.Judged, Reached: rec.Reached, Retest: s.Name, Spent: rec.Spent, Counted: rec.Counted, Sized: rec.Sized, Last: rec.Last}
	return &StateWrite{Issue: is.ID, Record: now, Retest: why}, true, nil
}

// personReady says whether the issue, in the developer's state s, was
// put back in ready by a person after the tester refused it and the line
// blocked it: its record says blocked from the tester's state, the
// tester's last word is a refusal, and the labelling is later than the
// block. The line keeps it there, no move to its tests: they were
// refused, and the person decided. kept: it was already said, on this
// labelling.
func personReady(cfg *routing.Config, s routing.State, rec Record, had bool, refused, labeled string) (ok, kept bool) {
	to, found := testsState(cfg, s)
	if !found || !had || refused == "" {
		return false, false
	}
	if rec.Person != "" && rec.Person == labeled {
		return true, true
	}
	if rec.State == BlockedState && rec.From == to.Name && labeled != "" && later(labeled, rec.Since) {
		return true, false
	}
	return false, false
}

// retestBody writes a ready issue's move to the tester's state — its
// labels — and is the line's comment saying why; or, for one a person
// put back, the comment alone.
func retestBody(f forge.Forge, cfg *routing.Config, t forge.Target, w StateWrite) (string, error) {
	left, _ := cfg.State(w.Record.Retest)
	to, _ := testsState(cfg, left)
	if w.RetestKept != "" {
		return record.Said("workline's line", "finds this issue without its tests, and leaves it", w.RetestKept,
			fmt.Sprintf("a person decides: moves it to %s by its label `%s`, or writes its tests; meanwhile it is not counted in %s's WIP number", to.Name, to.Label, left.Name)) +
			"\n\n" + recordMarker(w.Record), nil
	}
	add, remove, err := cfg.Move(to.Name)
	if err != nil {
		return "", err
	}
	if err := f.Label(t, add, remove); err != nil {
		return "", err
	}
	return record.Said("workline's line", "moves this issue to "+to.Name+", for its tests", w.Retest,
		fmt.Sprintf("the %s writes them, then the issue is %s again; to undo, put `%s` back", to.Role, left.Name, left.Label)) +
		"\n\n" + recordMarker(w.Record), nil
}

// anticipate counts an issue whose step started in its next state, so
// the steps after it in the same run see it there.
func anticipate(cfg *routing.Config, is *forge.Issue, next string) {
	if add, gone, err := cfg.Move(next); err == nil && next != "" { // its priority kept: one Urgent passes Ready at a time
		is.Labels = append(slices.DeleteFunc(slices.Clone(is.Labels), func(l string) bool { return slices.Contains(gone, l) }), add...)
	}
}
