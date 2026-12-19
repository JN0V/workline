package states

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// stepFacts is what decide reads of one issue's step: the facts stepOf
// gathers first, values, and later, what decide asks of the forge on the
// branches that read it.
type stepFacts struct {
	cfg *routing.Config
	is  forge.Issue
	// s: the state its labels put it in; name: the role s wakes on it.
	s    routing.State
	name string
	// rec: the line's record of it (had: there is one); spec: the
	// reviewer's comment's hash; refused: the tester's refusal of it.
	rec     Record
	had     bool
	spec    string
	refused string
	// notes: its comments, with their authors; comments: their bodies.
	notes    []forge.Note
	comments []string
	// trail: when its state's label was put on, and its links.
	trail forge.Trail
	// person: a person's ready the line leaves in place after the
	// tester's refusal (personReady); personKept: said once already.
	person, personKept bool
	// at: the moment decide stamps (Ran, Since) and compares with
	// (SameTick, ErrorBackoff), read by stepOf before decide runs; the
	// asks read the clock of their own (timedOut, woken, parent).
	at time.Time
	// later answers what costs a forge call, asked on the branches that
	// read it alone: never one call more than stepOf made before the cut.
	later stepAsks
}

// stepAsks is what decide asks of the forge, each on the branch that
// reads it: a fact gathered eagerly would be a forge call more on every
// other branch. forgeAsks answers from the forge; a test answers with
// values.
type stepAsks interface {
	// timedOut: what waits on a person past the product owner's delay,
	// its key and what the line says; or waits, a wait within it
	// (timeout.go).
	timedOut(rec Record) (key, said, waits string, err error)
	// freed: why the developer's issue is free for it again, "" when it
	// is not; the record, a hop more for a claim let go (freed.go).
	freed(rec Record) (Record, string, error)
	// parent: a parent's step, its parts told; its findings added to
	// out, handled when it said what the parent waits on (parent.go).
	parent(out *Result) (*stateStep, bool, error)
	// round: the developer's open pull request on it, nil when none
	// (round.go).
	round() (*forge.MergeRequest, error)
	// room: why its step waits for room in the state after, since when
	// it waited; passed, the issues it was let past (wip.go, waits).
	room(since time.Time) (why, passed string, err error)
	// woken: the record of a step waking the developer, the issues it
	// holds then (freed.go).
	woken(now Record) (Record, error)
}

// decide is the step of one issue, from its facts alone (stepFacts):
// the step to run, else nil, or the record to write; what the line says
// of it added to res. Its own code reads no forge, git nor clock: what
// costs a forge call it asks of f.later, on the branches that read it,
// and those asks may read the forge and the clock.
func decide(res *Result, f stepFacts) (*stateStep, *StateWrite, error) {
	cfg, is, s, name := f.cfg, f.is, f.s, f.name
	rec, had, spec, refused := f.rec, f.had, f.spec, f.refused
	notes, comments, trail := f.notes, f.comments, f.trail
	person, personKept := f.person, f.personKept
	where := fmt.Sprintf("#%d", is.ID)
	if s.Name != refineState {
		spec = "" // a review is read in refine alone: no other state woken by it
	}
	if had && rec.Labels == "" {
		// A record from before Labels: a person's yes put on since its
		// last run is new input (ADR-0063, §3), the others seen.
		rec.Labels = labelsBefore(is, rec, trail)
	}
	now, ok := due(cfg, s, is, trail.Labeled, spec, rec, had)
	changed := ok // due on a new state, label, body or review: not a retry (typedDue)
	var inputs map[string]string
	given := ""
	if s.Name == refineState && name == record.Keeper {
		given = givenNow(comments)
	}
	if l, on := lastOn(rec, name, now, talkHash(comments), given); ok && had && on {
		// Due anew on the input of its role's last run there (#1157): a
		// revisit moved it back, nothing in it changed. Code said lacking
		// is given, or a person's, as in its step (outcome.go); refine,
		// read again, would get the same: a person's.
		why := ""
		switch {
		case l.Said != "" && l.Times > 1:
			why = fmt.Sprintf("the %s said again it lacks code in its state %s, given what it named, and nothing changed since: %s; a person names the files it needs in a comment", name, s.Name, l.Said)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "needs-spent", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		case l.Said != "":
			inputs = map[string]string{inputname.NeedsInput: l.Said}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-given", Level: "info", Where: where,
				Message: fmt.Sprintf("the %s said it lacks code on this same input: run again, given %s", name, l.Said)})
		case rec.State == BlockedState && rec.From == s.Name:
			// Blocked from refine itself: a block from a state further on
			// is news its read never saw, read again.
			why = fmt.Sprintf("the %s read it in %s before it was blocked, on this same text, code and comments: no run is due until its text, a comment on it or its label changes", strings.ReplaceAll(name, "-", " "), s.Name)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-same-input", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		}
		if why != "" {
			return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, comments, f.at), Blocked: why}, nil
		}
	}
	retried := false
	if !ok && had {
		// Its last run on this input a machine error, or short of code
		// (ADR-0063, §5): run again, wait, or a person (outcome.go).
		// A step run alone in its state's place (#1150) is retried alone,
		// its errors and block said as that role's.
		again := name
		if rec.Alone != "" && rec.State == s.Name {
			again = rec.Alone
		}
		var block *StateWrite
		var waits bool
		if ok, now, inputs, block, waits = typedDue(res, again, s, is, rec, comments, f.at); block != nil || waits {
			return nil, block, nil
		}
		retried = ok
	}
	if person && (!personKept || ok) {
		now.Person = trail.Labeled // a person's ready, kept: said once in the record
	}
	reviewed := s.Name == refineState && slices.Contains(cfg.Events[IssueEvent], record.SpecReviewer)
	// Due on a new body or review, its own drafts and their review alone,
	// while they wait on a person (#1127): not due, unless the delay
	// passed (timedOut) or something else wakes it below. A retry
	// (typedDue) is never held.
	// Its drafts not yet reviewed, the reviewer routed (#1150): the
	// reviewer's step alone, the review pending, not missing; held the
	// same, the delay passed or something else waking it below.
	held, unreviewed, reviewAlone := false, false, false
	if changed && reviewed && name == record.Keeper {
		held, unreviewed = draftsHeld(is, trail.Labeled, comments, notes, rec, had)
	}
	if held || unreviewed {
		ok = false
	}
	if !ok && !unreviewed && reviewed && rec.Asked != rec.Body {
		// Acted on, the reviewer never asked on this body: a record from
		// before it read the spec in refine's own run (#840). Due again,
		// once, while its spec waits on a review.
		ok = specWaits(is, comments)
	}
	if !ok && !unreviewed && reviewed && rec.Asked == rec.Body && rec.ReviewAgain != rec.Body && specWaits(is, comments) {
		// Asked on this body, and still no review (#1070): the reviewer
		// skipped it then, as it did an issue whose Need is its text on
		// top (#1062). Due once more, for the reviewer; then acted.
		ok = true
		now.ReviewAgain = rec.Body
		if name == record.Keeper {
			// Only its drafts waiting (#1150): the reviewer alone.
			_, reviewAlone = draftsHeld(is, trail.Labeled, comments, notes, rec, had)
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-review-missing", Level: "info", Where: where,
			Message: "its drafts wait on a spec review that has not come on this text: woken again, once, for the reviewer"})
	}
	if !ok && reviewed && rec.Revise != rec.Spec {
		// The review answered by asking a person for a section the product
		// owner rewrites now, its Verification or Scope (ADR-0060): due
		// again, once a review, the section rewritten without the person.
		st, _, _ := record.ReadState(comments, name) // one that does not read gives none to rewrite
		ok = len(record.Unrevised(is, st, comments)) > 0
	}
	if !ok && reviewed && name == record.Keeper && had && rec.Revise == rec.Spec && rec.Body == record.BodyDigest(is.Body) && rec.Dropped != rec.Body {
		// The product owner answered the review open on this body and the
		// body is the same: its rewrite was dropped (#1355). Woken again,
		// once a body; then the issue waits for a person.
		st, _, _ := record.ReadState(comments, name)
		if r := record.SpecOpen(is, comments); st != nil && st.Dropped == rec.Body && r != nil && r.Body == st.Answered && len(record.Revisable(is, st, r)) > 0 {
			ok = true
			now.Dropped = rec.Body
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-dropped", Level: "info", Where: where,
				Message: "the product owner's rewrite of the section the reviewer's finding lies in was not written, the body the same: woken again, once a body"})
		}
	}
	if !ok && s.Name == refineState && name == record.Keeper && had {
		// A person wrote since the product owner last read the issue — an
		// answer to the reviewer's question, or to its own (#1331): woken
		// once for their word, never again on the same comments.
		n, unheard, held := commentsHeld(is, notes)
		switch {
		case unheard && (n > rec.Heard || rec.HeardLast != "" && rec.HeardLast != commentsLast(is, notes)):
			ok = true
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-comment", Level: "info", Where: where,
				Message: "a person commented since the product owner last read it: woken once, to read their word"})
		case held && rec.AnswerHeld != n && ranWithin(rec, SameTick, f.at):
			// Held in this very tick: read once more at the next one.
			// A second run of the same role on one issue in the same
			// tick spends tokens on what the first just read (SameTick).
			// It waits on that time, said, never with no status (#3153).
			ran, _ := time.Parse(time.RFC3339, rec.Ran)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where,
				Message: "the product owner's run held a person's comment it read, its ready held or their question asked again: read once more at the next run, from " + ran.Add(SameTick).UTC().Format(time.RFC3339)})
			res.Waiting = append(res.Waiting, is.ID)
			return nil, nil, nil
		case held && rec.AnswerHeld != n:
			// Its ready held for their word, nothing of it written in
			// the spec, or the question they answered asked again
			// (#2781): woken once more, to read it again.
			ok, now.AnswerHeld = true, n
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-comment-held", Level: "info", Where: where,
				Message: "the product owner's run was held: a person's comment it read is not in the spec, its ready held or their question asked again; woken once more, to read their word again"})
		}
	}
	personWaits := "" // a question, or drafts, waiting on a person within the delay (#1082)
	if !ok && s.Name == refineState && name == record.Keeper {
		// A question, or drafts, waiting on a person past the product
		// owner's delay: woken once, to take its assumption (ADR-0060).
		key, said, waits, err := f.later.timedOut(rec)
		if err != nil {
			return nil, nil, err
		}
		personWaits = waits
		if key != "" {
			ok, now.Timeout = true, key
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-timeout", Level: "info", Where: where, Message: said})
		}
		if held && !ok && personWaits == "" {
			ok = true // nothing waits on a person after all: due as it was
		}
	}
	role := name
	if retried && rec.Alone != "" && rec.State == s.Name {
		role = rec.Alone
	}
	if reviewAlone {
		role = record.SpecReviewer
	}
	if unreviewed && !ok {
		// Not timed out, nothing else due: the reviewer reads the drafts,
		// the product owner not called (#1150).
		ok, role = true, record.SpecReviewer
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-review-pending", Level: "info", Where: where,
			Message: "its drafts wait on their spec review, not yet on this text: the reviewer reads them, the product owner is not called"})
	}
	if !ok && s.Name == refineState && name == record.Keeper && (!had || !ranWithin(rec, SameTick, f.at)) {
		// Not within the same tick as its last run (SameTick, not the
		// error backoff): what it left unread waits for the next tick, never a second step on the same tick
		// (ADR-0063, step 1; #1091).
		// Read on this body and left unrefined, nothing waiting on a
		// person (#951): woken again only for code its last read was not
		// given (#980); on the same code it waits on its reporter, the
		// product owner's note the reason, never Blocked.
		if lacks, sources := unrefined(is, notes); lacks != "" {
			again, said := refineAgain(rec, lacks, sources)
			if said == "" {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: unrefinedWaits(is, notes)})
				return nil, nil, nil
			}
			ok, now = true, again
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unrefined", Level: "info", Where: where, Message: said})
		}
	}
	if !ok && s.Name == refineState && name == record.Keeper && had && rec.Unread != rec.Body && unreadBody(notes) && !ranWithin(rec, ErrorBackoff, f.at) {
		// Woken on this body, and its state says the product owner never
		// read it (#1041): that run read nothing. Woken again, once a body.
		ok, now = true, rec
		now.Unread = rec.Body
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-unread-body", Level: "info", Where: where,
			Message: "the product owner's state says it never read this issue: woken again, once a body"})
	}
	if !ok && s.Name == refineState && name == record.Keeper && had && rec.Unread != rec.Body && unreadBody(notes) && ranWithin(rec, ErrorBackoff, f.at) {
		res.Waiting = append(res.Waiting, is.ID) // woken again after the backoff: the heartbeat goes on
	}
	if ok && s.Name == refineState && role == record.Keeper {
		now.Given = givenNow(comments) // the code this read gets: the same next time wakes it no more (#980)
		now.Heard, _ = commentsUnheard(is, notes)
		now.HeardLast = commentsLast(is, notes) // the comments this read gets: woken for those no more (#1331)
	}
	if ok && reviewed {
		now.Asked = now.Body // the reviewer runs after the product owner: never due again for this alone
		now.Revise = now.Spec
	}
	if !ok && s.Role == "tester" && refused != "" {
		// The tester's run on it refused, its state the same: never left
		// as acted, which nothing would wake again (#794). Blocked, why
		// on the issue; a person moves it back.
		why := refusedWhy + s.Name + ": " + refused
		res.Findings = append(res.Findings, verdict.Finding{Rule: "tests-refused", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, comments, f.at), Blocked: why}, nil
	}
	if !ok && had && s.Role == developerRole {
		// Left free by the developer since it was woken: its claim let
		// go, or the issue it was passed over for held no more (#894).
		rec, why, err := f.later.freed(rec)
		if err != nil {
			return nil, nil, err
		}
		if why != "" {
			ok, now = true, rec
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-freed", Level: "info", Where: where, Message: why})
		}
	}
	if !ok && s.Name == refineState && name == record.Keeper && had {
		// The tester found no test possible, and the product owner's run
		// on that text picked no proof nor rewrote it (#1053): neither
		// can settle it. Blocked, the tester's reason said — never left
		// in refine with nothing due.
		if reason, waits := noTestUnsettled(is, comments); waits {
			why := unsettledWhy
			res.Findings = append(res.Findings, verdict.Finding{Rule: "no-test-unsettled", Level: "warn", Where: where,
				Message: why + ": moved to " + BlockedState + "; the tester said: " + reason})
			return nil, &StateWrite{Issue: is.ID, Record: blocking(rec, s.Name, why+"; the tester said: "+reason, comments, f.at), Blocked: why + "; the tester said: " + reason}, nil
		}
	}
	if !ok && personWaits != "" {
		// Acted on, and what it lacks is a person's: said, with the day
		// the product owner takes its assumption, never silent (#1082).
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: personWaits})
		res.Waiting = append(res.Waiting, is.ID) // a time pending: the heartbeat goes on
		return nil, nil, nil
	}
	if !ok && s.Name == refineState && name == record.Keeper {
		// A parent in refine, split for its size, nothing else due: told
		// as its parts close, as with no state (parent.go, #1208).
		before := len(res.Findings)
		st, handled, err := f.later.parent(res)
		if err != nil || st != nil {
			return st, nil, err
		}
		if handled {
			return nil, nil, nil // it waits on its open parts or a person's yes, said
		}
		res.Findings = res.Findings[:before]
	}
	if !ok && s.Name == refineState && name == record.Keeper && had && rec.State == refineState && !slices.Contains(res.Waiting, is.ID) {
		// The product owner was woken on it, and no rule above wakes it,
		// now or at a later tick, nor says what it waits on (#1800,
		// #2930): never left with no status, never Blocked. It waits on
		// its reporter. A run on this very text, code and comments that
		// drafted nothing says why: the product owner's note, a section
		// lacking, or complete with nothing to add.
		waits := readWaits(is)
		if l, on := lastOn(rec, name, rec, talkHash(comments), given); on && l.Idle {
			waits = unrefinedWaits(is, notes)
			if why := findingWaits(is, comments, rec); waits == "" && why != "" {
				waits = "waits for a person: " + why
			}
			if waits == "" {
				waits = idleWaits(is)
			}
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: waits})
		return nil, nil, nil
	}
	if !ok && s.Role == developerRole && had {
		// Its claim's agent wrote no code on this very body, nor said
		// why: the developer's pick passes it over, and a person's change
		// to its body is what frees it. Never left with no status, never
		// Blocked: it waits on its reporter, named.
		if waits := noCodeWaits(is, comments); waits != "" {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where, Message: waits})
			return nil, nil, nil
		}
	}
	if !ok {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-acted", Level: "info", Where: where,
			Message: fmt.Sprintf("its state, %s, woke the %s already, on the same body and labelling: nothing more to run", s.Name, name)})
		return nil, nil, nil
	}
	if mr, err := f.later.round(); err != nil {
		return nil, nil, err
	} else if mr != nil {
		// Back from a Scope ask or a hold (#1013): its round resumes on
		// its pull request, which the developer would pass over as a
		// claim. Nothing written: the round moves it.
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-round", Level: "info", Where: where,
			Message: fmt.Sprintf("its step is the developer's review round on its pull request %d, not a new claim", mr.ID)})
		return nil, nil, nil
	}
	judge := ""
	if cfg.MaxHops > 0 && now.Hops-now.Judged > cfg.MaxHops {
		// A loop's guard: its number kept, what happens at it the product
		// owner's judgement (hopsJudged), a person only when it says so.
		judge = fmt.Sprintf("%d state steps on this issue, past max-hops (%d): roles sent it back and forth; its state was %s",
			now.Hops, cfg.MaxHops, s.Name)
		if !slices.Contains(cfg.Events[IssueEvent], record.Keeper) {
			why := judge + "; no role weighs it here, the project not routing the " + record.Keeper + " on " + IssueEvent
			res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-capped", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
			return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, comments, f.at), Blocked: why}, nil
		}
	}
	if w := splitAfterTests(res, cfg, s, is, now, comments, f.at); w != nil {
		// Blocked on its size, the product owner reading it at once: its
		// guard is not judged in this step, said again at the next.
		return nil, w, nil
	}
	if judge != "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-capped", Level: "warn", Where: where,
			Message: judge + ": the " + roleSaid(record.Keeper) + " weighs it: on, another course, or a person"})
		now.Judged = now.Hops
	}
	since := waitedSince(s, rec, had, trail.Labeled)
	why, passed, err := f.later.room(since)
	judged := false
	if err != nil {
		return nil, nil, err
	} else if why != "" {
		// Its next state at its WIP number: the product owner weighs
		// whether it goes now; the number alone never holds it.
		holds := strings.TrimSuffix(why, roomSuffix(s))
		wf := wipFacts(s, is, trail.Labeled, holds)
		w, ask := weighOn(res, cfg, rec, had, s, is.ID, is.Body, wf)
		switch {
		case ask != nil:
			return ask, nil, nil
		case w == nil:
			return nil, waiting(res, s, why, rec, where, is.ID), nil
		case w.Answer == WeighWait:
			return nil, waiting(res, s, judgedWhy(holds, w)+roomSuffix(s), rec, where, is.ID), nil
		case w.Answer == WeighPerson:
			why := personWhy(wf.crossed, w)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "weighed-for-a-person", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
			return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, comments, f.at), Blocked: why}, nil
		}
		passed, judged = ": "+judgedWhy(holds, w), true
	}
	if now, err = f.later.woken(now); err != nil {
		return nil, nil, err
	}
	ai := ""
	if role == record.Keeper && judge == "" && changed && !retried && reviewed && cleanReview(is, notes, rec, now, had) {
		// Woken by a review that found nothing important open on its
		// text, all its sections there: its move to ready takes no
		// judgement, the engine's with no agent (principle 4).
		ai = "none"
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-ready-clean", Level: "info", Where: where,
			Message: "the reviewer read its spec and found nothing important open: the product owner moves it to ready, with no agent"})
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-wakes", Level: "info", Where: where,
		Message: fmt.Sprintf("its state, %s, wakes the %s%s", s.Name, role, passed)})
	now.Ran = f.at.UTC().Format(time.RFC3339)
	now.Alone = ""
	if role != name {
		now.Alone = role // its retry runs it alone again
	}
	return &stateStep{role: role, next: s.Next, write: StateWrite{Issue: is.ID, Record: now}, inputs: inputs, from: s, since: since, rec: rec, tier: record.SizeTier(is.Labels), ai: ai, judged: judged, judge: judge}, nil, nil
}
