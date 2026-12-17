package acts

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Undoing (ADR-0026): a person undoing one of the role's acts, of any kind,
// puts that kind back to propose, as a closing reopened does (ADR-0025).
// Each is found mechanically, at the next run, from what the record says
// the role set and what the forge shows now.

// undoable are the kinds of act, other than closings, the record keeps to
// find undone.
var undoable = []string{"rename", "order", "effort", "milestone", "ready", "unready", "split", "depend"}

// doneMax bounds the acts the record keeps to find undone: the newest.
const doneMax = 200

// recordDone keeps an act of the role's to find it undone at a later run:
// the newest of each issue and kind. A move the engine made on its own (a
// slip) is not the role's choice, and a person's tick is theirs.
func (p *Plan) recordDone(c record.Proposal) {
	if !slices.Contains(undoable, c.Do) || c.Ticked != "" || c.From != "" {
		return
	}
	if src, ok := axisOf(c); ok && src.Hidden() {
		return // its values would show in the issue's state: not watched (ADR-0040)
	}
	is := p.issues[c.Issue]
	d := record.Done{Issue: c.Issue, Act: c.Do, Level: p.config.Level}
	switch c.Do {
	case "rename":
		d.Was, d.Set = is.Title, c.Title
	case "order":
		d.Was, d.Set = strconv.Itoa(record.Priority(is)), strconv.Itoa(c.Priority)
	case "effort":
		d.Was, d.Set = strconv.Itoa(record.Effort(is)), strconv.Itoa(c.Effort)
	case "milestone":
		d.Was, d.Set = is.Milestone, c.Milestone
	case "depend":
		// Each depend on an issue kept: the blockers it added, together.
		for _, o := range p.Record.Done {
			if o.Issue == c.Issue && o.Act == "depend" && o.Set != "" {
				d.Set = o.Set + ","
			}
		}
		d.Set += joinIDs(c.BlockedBy)
	}
	p.Record.Done = slices.DeleteFunc(p.Record.Done, func(o record.Done) bool { return o.Issue == d.Issue && o.Act == d.Act })
	p.Record.Done = append(p.Record.Done, d)
	if n := len(p.Record.Done); n > doneMax {
		for _, o := range p.Record.Done[:n-doneMax] {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "act-unwatched", Level: "info", Where: fmt.Sprintf("#%d", o.Issue),
				Message: fmt.Sprintf("its %s is no longer watched for a person undoing it: the record keeps the newest %d acts", o.Act, doneMax)})
		}
		p.Record.Done = p.Record.Done[n-doneMax:]
	}
}

// Below is where a line of the role's comment says the comment it wrote
// to the reporter is, until it links to it.
const Below = "in the comment below"

// The acts kept: those of the last DidDays days, at most didMax over the
// backlog, each said in at most didLine characters.
const (
	DidDays = 35
	didMax  = 200
	didLine = 240
)

// recordDid keeps an act the role did, with today's day.
func (p *Plan) recordDid(c record.Proposal) {
	if c.Do == "keep" || c.Do == "undepend" || c.From != "" {
		return
	}
	now := clock.Now().UTC()
	line := record.Describe(c, "Closed")
	var to *record.ReporterComment
	switch {
	case c.Do == "refine" && !c.ToReporter:
		line = refined(c, p.config.SourcesNamed)
	case c.Do == "ask" || c.Do == "refine":
		// What it asked or proposed is in that comment, which notifies
		// them: said here, never written twice.
		line, to = wrote(c), &record.ReporterComment{Proposes: c.Do == "refine", AtRound: c.Round}
	}
	if utf8.RuneCountInString(line) > didLine {
		line = string([]rune(line)[:didLine-1]) + "…"
	}
	oldest := now.AddDate(0, 0, -DidDays).Format(record.DateLayout)
	p.Record.Did = slices.DeleteFunc(p.Record.Did, func(d record.Did) bool { return d.Day < oldest })
	d := record.Did{Issue: c.Issue, Act: c.Kind(), Level: p.config.Level, Day: now.Format(record.DateLayout), Line: line, Yes: c.Ticked, To: to,
		At: p.config.Read.At, Body: p.config.Read.Bodies[c.Issue]}
	if c.Ticked == "" {
		d.Model = p.config.Read.Model
	}
	if d.Act == "ready" && slices.ContainsFunc(p.Record.Did, func(e record.Did) bool {
		return e.Issue == d.Issue && e.Act == d.Act && e.Day == d.Day && e.Line == d.Line && record.Bare(e.Yes) == record.Bare(d.Yes)
	}) {
		return // a ready said again that day, the same, on an issue already ready: no new line
	}
	p.Record.Did = append(p.Record.Did, d)
	if n := len(p.Record.Did); n > didMax {
		p.Findings = append(p.Findings, verdict.Finding{Rule: "acts-unkept", Level: "info",
			Message: fmt.Sprintf("%d older acts of the last %d days no longer kept in the role's record, which keeps the newest %d: the forge's history of each issue still holds them", n-didMax, DidDays, didMax)})
		p.Record.Did = p.Record.Did[n-didMax:]
	}
}

// wrote says, on the issue, that the role wrote to its reporter, and
// where: the question or the proposal is in that comment, not repeated.
func wrote(c record.Proposal) string {
	switch {
	case c.Do == "refine":
		return "Proposed sections to the reporter, who is outside the project, " + Below + ": nothing is written in the issue until they or a maintainer agree."
	case c.Round > 1:
		return "Asked the reporter again, after their answer, " + Below + "."
	}
	return "Asked the reporter a question, " + Below + "."
}

// unaccept takes a person's yes off a parent: one given to its closing,
// a part open again since (#1208), or one left on it with no closing
// proposed (#1213), never a yes to it. Said in the role's comment, with
// what comes next, then.
func (p *Plan) unaccept(c record.Proposal, why, then string) {
	if p.Unaccepted == nil {
		p.Unaccepted = map[int]string{}
	}
	p.Unaccepted[c.Issue] = why
	now := clock.Now().UTC()
	line := fmt.Sprintf("Took `%s` off #%d, put by %s: %s; %s.", record.LabelAccepted, c.Issue, c.Ticked, strings.TrimSuffix(why, "."), then)
	p.Record.Did = append(p.Record.Did, record.Did{Issue: c.Issue, Act: "unaccept", Level: p.config.Level, Day: now.Format(record.DateLayout), Line: line,
		At: p.config.Read.At, Body: p.config.Read.Bodies[c.Issue]})
}

// MovedBack says whether workline's own account, not a person, last took
// the issue's ready off — `workline:ready` or, on its way there,
// `workline:needs-tests` —, as the forge's label events say: a move of
// the line (ADR-0059), never a ready a person undid. A forge that keeps
// no label events: an issue back in refine or blocked is read so. An
// issue in doing — the developer's claim — moved on by the line, whoever
// took the label off: a person's token runs the developer on a PC.
func MovedBack(f forge.Backlog, is forge.Issue) (bool, error) {
	if slices.Contains(is.Labels, record.StateLabel("doing")) {
		return true, nil
	}
	if events, err := f.LabelEvents(is.ID); err == nil {
		for i := len(events) - 1; i >= 0; i-- {
			if e := events[i]; !e.Added && (e.Label == record.LabelReady || e.Label == record.LabelNeedsTests) {
				return e.Bot, nil
			}
		}
	}
	// No removal the forge says: read from the state it is in.
	return slices.Contains(is.Labels, record.LabelToRefine) || slices.Contains(is.Labels, record.LabelBlocked), nil
}

// readiedByPerson is who last put the issue's ready back —
// `workline:ready` or `workline:needs-tests` —, as the forge's label
// events say: "" when workline's own account did, or the forge keeps no
// label events.
func readiedByPerson(f forge.Backlog, is forge.Issue) (string, error) {
	events, err := f.LabelEvents(is.ID)
	if err != nil {
		if errors.Is(err, forge.ErrUnreachable) {
			return "", err
		}
		return "", nil
	}
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; e.Added && (e.Label == record.LabelReady || e.Label == record.LabelNeedsTests) {
			if e.Bot || e.Author == "" {
				return "", nil
			}
			return "@" + e.Author, nil
		}
	}
	return "", nil
}

// findUndone reads what a person did to the acts the record keeps: those
// undone, with their evidence, and those that still stand; and the
// blockers the role set on each open issue (own). An act whose issue is
// closed, or whose value a person set to a third, is no longer the role's
// to watch.
func findUndone(f forge.Backlog, role string, open map[int]forge.Issue, done []record.Done) (standing []record.Done, undone []record.Undo, own map[int][]int, err error) {
	var all map[int]forge.Issue // read once, when a split is watched
	own = map[int][]int{}
	for _, d := range done {
		is, isOpen := open[d.Issue]
		if !isOpen {
			if d.Act != "split" {
				continue
			}
			kept, err := closedSplit(f, role, open, d.Issue, own)
			if err != nil {
				return nil, nil, nil, err
			}
			if kept {
				standing = append(standing, d)
			}
			continue
		}
		var evidence string
		gone := false
		switch d.Act {
		case "rename":
			switch {
			case is.Title == d.Was:
				evidence = fmt.Sprintf("#%d renamed back to %q by a person; the role had set %q", d.Issue, d.Was, d.Set)
			case is.Title != d.Set:
				gone = true
			}
		case "order":
			switch now := strconv.Itoa(record.Priority(is)); {
			case now == d.Was:
				evidence = fmt.Sprintf("#%d's priority put back to %s by a person; the role had set %s", d.Issue, priorityName(d.Was), priorityName(d.Set))
			case now != d.Set && scale.Used.Detected:
				// Changed after the role set it: corrected, as cleared
				// (ADR-0040), never written again there.
				evidence = fmt.Sprintf("#%d's priority changed to %s by a person; the role had set %s", d.Issue, priorityName(now), priorityName(d.Set))
			case now != d.Set:
				gone = true
			}
		case "effort":
			if now := strconv.Itoa(record.Effort(is)); now != d.Set && scale.Used.Effort.Said != "" {
				evidence = fmt.Sprintf("#%d's effort changed to %s by a person; the role had set %s", d.Issue, effortName(now), effortName(d.Set))
			}
		case "milestone":
			switch {
			case is.Milestone == d.Was:
				evidence = fmt.Sprintf("#%d put back in %s by a person; the role had put it in %q", d.Issue, milestoneName(d.Was), d.Set)
			case is.Milestone != d.Set:
				gone = true
			}
		case "depend":
			// A blocker the role added, still open, no longer one: a person
			// took the link or the line off. All closed: nothing to watch.
			now, left := record.Blockers(is), 0
			for _, f := range strings.Split(d.Set, ",") {
				b, err := strconv.Atoi(f)
				if err == nil {
					own[d.Issue] = append(own[d.Issue], b)
				}
				if _, isOpen := open[b]; err != nil || !isOpen {
					continue
				}
				left++
				if !slices.Contains(now, b) && evidence == "" {
					evidence = fmt.Sprintf("#%d no longer waits on #%d: a person took off the link the role set", d.Issue, b)
				}
			}
			gone = left == 0
		case "ready":
			if record.Readied(is) {
				break
			}
			engine, err := MovedBack(f, is)
			if err != nil {
				return nil, nil, nil, err
			}
			if engine {
				// A step of the line moved it on (ADR-0059): the tester
				// finding no test possible, an objection on the need, a
				// cap, a person's yes to the role's own unready. No act
				// of the role's undone.
				gone = true
				break
			}
			evidence = fmt.Sprintf("#%d's label %s taken off by a person; the role had moved it to ready", d.Issue, record.LabelReady)
		case "unready":
			// Back in refine, it stands; ready again by the line — the
			// role's own ready, the tester's —, gone; by a person, undone.
			switch {
			case record.Readied(is):
				person, err := readiedByPerson(f, is)
				if err != nil {
					return nil, nil, nil, err
				}
				if person == "" {
					gone = true
					break
				}
				evidence = fmt.Sprintf("#%d put back to ready by %s; the role had moved it back to refine", d.Issue, person)
			case !slices.Contains(is.Labels, record.LabelToRefine):
				gone = true
			}
		case "split":
			st, err := splitState(f, role, d.Issue)
			if err != nil {
				return nil, nil, nil, err
			}
			if st == nil || len(st.Split) == 0 {
				break // its children not recorded yet, or its state unread: watched again
			}
			for child, blockers := range st.After {
				own[child] = append(own[child], blockers...)
			}
			if all == nil {
				list, err := f.AllIssues()
				if err != nil {
					return nil, nil, nil, err
				}
				all = map[int]forge.Issue{}
				for _, x := range list {
					all[x.ID] = x
				}
			}
			closed := 0
			for _, id := range st.Split {
				ch, ok := all[id]
				switch {
				case ok && ch.Closed && ch.Reason == "not_planned":
					evidence = fmt.Sprintf("#%d, split from #%d by the role, closed as not planned by a person", id, d.Issue)
				case !ok || ch.Closed: // closed, or gone from the forge: deleted, moved
					closed++
				}
				if evidence != "" {
					break
				}
			}
			gone = evidence == "" && closed == len(st.Split) // no child left open: nothing left to undo
		}
		switch {
		case evidence != "":
			undone = append(undone, record.Undo{Issue: d.Issue, Act: d.Act, Evidence: evidence})
		case !gone:
			standing = append(standing, d)
		}
	}
	return standing, undone, own, nil
}

// closedSplit reads a split parent closed while its parts still wait on
// one another: those links are still the role's own, read from its state
// into own until no part that waits is open (ADR-0028). kept says it is
// still watched: a part waits, or its state does not read — read again at
// the next run. A parent the forge no longer gives is let go.
func closedSplit(f forge.Backlog, role string, open map[int]forge.Issue, parent int, own map[int][]int) (kept bool, err error) {
	st, err := splitState(f, role, parent)
	switch {
	case errors.Is(err, forge.ErrUnreachable):
		return false, err
	case err != nil:
		return false, nil
	case st == nil:
		return true, nil
	}
	for child, blockers := range st.After {
		if _, ok := open[child]; ok {
			own[child], kept = append(own[child], blockers...), true
		}
	}
	return kept, nil
}

// closedParents are the split parents, closed, that a part still open and
// waiting on an issue names, each once and in order (#393): the parent's
// state holds the links the split set among its parts, and the issues
// read are the open ones only. Those the record holds already are left
// out (done: an old report's split).
func closedParents(open map[int]forge.Issue, done []record.Done) []int {
	var out []int
	for _, is := range open {
		id := record.ParentOfPart(is.Body)
		if _, isOpen := open[id]; id == 0 || isOpen || len(record.Blockers(is)) == 0 {
			continue
		}
		if !slices.ContainsFunc(done, func(d record.Done) bool { return d.Issue == id && d.Act == "split" }) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// splitState is a split parent's state as its comment holds it: empty
// when it has none; nil when it does not read — never taken for none.
func splitState(f forge.Backlog, role string, id int) (*record.State, error) {
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		return nil, err
	}
	st, found, err := record.ReadState(forge.Bodies(notes), role)
	switch {
	case err != nil:
		return nil, nil
	case !found:
		return &record.State{}, nil
	}
	return st, nil
}

// priorityName says a priority the ledger keeps as its level's number.
func priorityName(n string) string {
	l, _ := strconv.Atoi(n)
	return scale.Value(l)
}

// effortName says an effort the ledger keeps as its level's number.
func effortName(n string) string {
	l, _ := strconv.Atoi(n)
	return scale.EffortValue(l)
}

func milestoneName(m string) string {
	if m == "" {
		return "no milestone"
	}
	return fmt.Sprintf("%q", m)
}

// splitDrafts parts a refine at a cautious level: what the code shows
// (Scope, Verification, their sources), written; the Need and Validation
// drafts, proposed. Not when the text is a person's already — agreed to in a
// reply, accepted by the label — nor proposed to an outsider in a comment;
// ok is false then, and when it holds no draft.
func (p *Plan) splitDrafts(c record.Proposal, role string) (facts, drafts record.Proposal, ok bool) {
	is := p.issues[c.Issue]
	if c.ToReporter || c.Agreed != "" || record.Accepted(is) {
		return c, c, false
	}
	facts, drafts = c, c
	facts.Need, facts.Example, facts.Steps, facts.Validation, facts.Description = "", "", "", "", ""
	facts.Lift, facts.Repeated = false, nil // the drafts' own: said with them
	drafts.Scope, drafts.Verification, drafts.Sources = "", "", nil
	_, facts.Added, _ = Refine(is.Body, facts, role)
	_, drafts.Added, _ = Refine(is.Body, drafts, role)
	return facts, drafts, len(drafts.Added) > 0
}
