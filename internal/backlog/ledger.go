package backlog

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/verdict"
	"github.com/JN0V/workline/internal/work"
)

// What the role holds is kept on each issue, never in a report (ADR-0038):
// the acts it proposes there, waiting on a person's yes; the acts it did
// alone, a person may undo; what it did, each with its day — all in the
// issue's own state comment, its one comment, edited in place. An issue
// waiting on a person bears the label workline:proposed (GitLab:
// workline::proposed): a saved filter on it is what waits on a person.
// What the role knows of the whole backlog is read from these, each run;
// none of it is kept anywhere else.

// The labels of a proposal (ADR-0038): the role's, on an issue waiting on
// a person; and a person's yes, read in either spelling.
const (
	LabelProposed  = "workline:proposed"
	scopedProposed = "workline::proposed"
	scopedAccepted = "workline::accepted"
)

// ProposedLabel is the label the role puts on an issue waiting on a person,
// as the forge names it: scoped on GitLab.
func ProposedLabel(f any) string {
	if forge.ScopedLabels(f) {
		return scopedProposed
	}
	return LabelProposed
}

// AcceptedLabel is the label a person agrees with, as the role creates it
// on the forge: scoped on GitLab, so it replaces workline::proposed where
// the plan has scoped labels exclusive. Either spelling is a yes.
func AcceptedLabel(f any) string {
	if forge.ScopedLabels(f) {
		return scopedAccepted
	}
	return LabelAccepted
}

// acceptedLabels are a person's yes, in both spellings.
var acceptedLabels = []string{LabelAccepted, scopedAccepted}

// Proposed says whether an issue bears the role's label, either spelling.
func Proposed(is forge.Issue) bool {
	return slices.Contains(is.Labels, LabelProposed) || slices.Contains(is.Labels, scopedProposed)
}

// UndoneMax is how many acts of a kind done alone a person undoes, across
// the issues, before that kind is proposed on every issue; one undone is
// proposed again on its own issue only (ADR-0038, amended).
const (
	UndoneMax      = 3
	UndoneMaxLimit = 20
)

// ProposalsMax is how many issues may wait on a person at once before the
// role slows down: past it, a run reads only the issues a person answered
// on (ADR-0038: silence is never a yes).
const (
	ProposalsMax      = 10
	ProposalsMaxLimit = 100
)

// plusOne is a comment that says nothing but agreement or a vote: never an
// answer to read.
var plusOne = regexp.MustCompile(`^(?:[+-]1|:[+-]1:|:thumbsup:|:thumbsdown:|👍|👎|\s)+$`)

// Counted are an issue's comments that count (ADR-0038): its reporter's
// and the project's people's — never a bot's, an outsider's, an author
// the forge neither names nor says is of the project, the engine's own,
// nor a bare "+1". The local forge names no author: whoever writes in
// the clone is of the project (#1331).
func Counted(notes []forge.Note, is forge.Issue) []forge.Note {
	var out []forge.Note
	for _, n := range notes {
		if _, engine := EngineMarker(n.Body); engine || strings.Contains(n.Body, "<!-- workline:") {
			continue
		}
		if !countsAnswer(n, is) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// countsAnswer says whether a comment, not the engine's, is one that
// counts: a person's, the reporter's or the project's.
func countsAnswer(n forge.Note, is forge.Issue) bool {
	return !n.Bot &&
		(n.Author != "" || n.Insider) &&
		(n.Author == is.Author || n.Insider) &&
		!plusOne.MatchString(strings.TrimSpace(n.Body))
}

// Heard is how many counted comments the state says the role read; a
// state written before it counted them (no `heard`) counted every
// comment not the engine's (`comments`): those it holds are taken as
// read, never more than there are now.
func Heard(st *State, counted int) int {
	switch {
	case st == nil:
		return counted
	case st.Heard == nil:
		return min(st.Comments, counted)
	}
	return *st.Heard
}

// LastID is the id of the n-th counted comment, the last one read when n
// were: "" when n is 0 or the forge names no id.
func LastID(counted []forge.Note, n int) string {
	if n <= 0 || n > len(counted) {
		return ""
	}
	return counted[n-1].ID
}

// SetHeard says the role read the first n counted comments of notes: the
// count and which the last one was.
func (st *State) SetHeard(n int, notes []forge.Note, is forge.Issue) {
	st.Heard, st.HeardLast = &n, LastID(Counted(notes, is), n)
}

// HeardIn is Heard on the counted comments themselves: when the state
// names the last comment it read and that one is not where it was, a
// comment was deleted and another written, and those after it are unread.
func HeardIn(st *State, counted []forge.Note) int {
	h := Heard(st, len(counted))
	if st == nil || st.HeardLast == "" || h <= 0 || h > len(counted) || counted[h-1].ID == st.HeardLast {
		return h
	}
	for i, n := range counted {
		if n.ID == st.HeardLast {
			return i + 1
		}
	}
	if len(counted) < h {
		return h // only some deleted
	}
	return h - 1
}

// Unheard are the counted comments the role has not read yet: a person's
// word on the issue since it last read it (ADR-0038). Which comment is the
// role's is told by its marker, never by its author: the role may write
// with a person's token.
func Unheard(st *State, notes []forge.Note, is forge.Issue) []forge.Note {
	counted := Counted(notes, is)
	if h := HeardIn(st, counted); h < len(counted) {
		return counted[h:]
	}
	return nil
}

// AnswerUnwrittenRule is said of a `ready` held for a person's comment
// read in its run, nothing of it written into the spec (#1331).
const AnswerUnwrittenRule = "answer-unwritten"

// answerUnwritten holds the agent's `ready` on an issue whose run read a
// person's comment and drafts no refine on it, its body as the role last
// read it (#1331): an answer to the reviewer's question, taken as in the
// spec already, shipped against it. A refine counts when it drafts a
// section of the spec, not the tester's Verification alone, and was not
// dropped before the ready. Held once on those comments: they stay
// unheard, read once more, the hold said; the role's next `ready` on them
// is taken. A person's yes (the label) and the engine's own acts are
// never held.
func (p *Plan) answerUnwritten(is forge.Issue, c *Proposal) (rule, why string) {
	if p.ledger == nil || c.Own || c.Ticked != "" || Accepted(is) {
		return "", ""
	}
	dropped := slices.ContainsFunc(p.Decisions, func(d Decision) bool { return d.Act.Do == "refine" && d.Act.Issue == c.Issue && d.Mode == Off })
	if p.refining[c.Issue] && !dropped {
		return "", ""
	}
	st, notes := p.ledger.States[c.Issue], p.ledger.Notes[c.Issue]
	fresh := Unheard(st, notes, is)
	counted := len(Counted(notes, is))
	if len(fresh) == 0 || st == nil || st.AnswerHeld == counted || st.Body == "" || st.Body != BodyDigest(is.Body) {
		// Nothing new, held once already, or its body written since the
		// role last read it: a person may have written their answer there.
		return "", ""
	}
	if p.Held == nil {
		p.Held = map[int][2]int{}
	}
	p.Held[c.Issue] = [2]int{counted - len(fresh), counted}
	who := "a person"
	if a := fresh[len(fresh)-1].Author; a != "" {
		who = a
	}
	return AnswerUnwrittenRule, fmt.Sprintf("not moved to ready: %s wrote on it, read in this run, and nothing was written into its spec; "+
		"what their comment settles goes into the %s with a `refine` first; it is read once more, and the next `ready` is taken", who, work.Name(work.Scope))
}

// AnswerUnheard says whether someone who counts — the reporter, a person
// of the project — wrote after the last round to an issue's reporter, and
// the role has not read it yet: an answer may change the text last
// proposed, and the agent reads it first (#390). A bot's comment or a
// stranger's is no answer; one the role read, leaving its text as it was,
// no longer holds it back.
func AnswerUnheard(st *State, notes []forge.Note, is forge.Issue, role string) bool {
	last := -1
	for i, n := range notes {
		if Round(n.Body, role) {
			last = i
		}
	}
	// The comments not read are the last ones counted: one is after the
	// round when any counted comment is.
	return last >= 0 && len(Counted(notes[last+1:], is)) > 0 && len(Unheard(st, notes, is)) > 0
}

// StillAside says whether an issue a person set aside stays so: its body
// as it was then, and no comment of a person since the role last read it.
// Either brings it back (ADR-0038).
func StillAside(st *State, is forge.Issue, notes []forge.Note) bool {
	return st != nil && st.Aside != "" && st.Aside == BodyDigest(is.Body) && len(Unheard(st, notes, is)) == 0
}

// Reading numbers the role's way of reading an issue. It is raised by a
// change that may give an issue the role read and left with nothing an
// act: a fix of what the engine dropped, of what the task tells the agent.
// An issue read under an older one is read again once (LeftBehind,
// BroughtBack). 2: a question asked before drops only itself, not the
// refine; an issue a comment brought back is read as any other.
const Reading = 2

// BroughtBack are the comments that brought back an issue a person set
// aside, when it was read for them under an older way of reading and
// stays aside: a counted comment written after the role's label came
// off (the forge's label events), heard since. Such an issue is read
// again once, as LeftBehind's, so a fix of how the role reads one
// reaches it (ADR-0038, amended). None when it is not aside, was read
// under this Reading, or lacks no section; a comment written with the
// "not now" brought nothing back.
func BroughtBack(b forge.Backlog, is forge.Issue, st *State, notes []forge.Note) ([]forge.Note, error) {
	if st == nil || st.Rules >= Reading || !StillAside(st, is, notes) || !lacking(is, st) {
		return nil, nil
	}
	counted := Counted(notes, is)
	heard := min(Heard(st, len(counted)), len(counted))
	if heard == 0 {
		return nil, nil
	}
	events, err := b.LabelEvents(is.ID)
	if err != nil {
		return nil, err
	}
	when := ""
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; !e.Added && (e.Label == LabelProposed || e.Label == scopedProposed) {
			when = e.Created
			break
		}
	}
	if at := heardAt(notes, is, when); at < heard {
		return counted[at:heard], nil
	}
	return nil, nil
}

// lacking says whether an issue lacks one of its four sections; one a
// person deleted is theirs, not lacking, and a person's text on top is
// its Need (NeedOnTop).
func lacking(is forge.Issue, st *State) bool {
	have := work.ByMeaning(is.Body)
	for _, m := range work.Required {
		if strings.TrimSpace(have[m].Text) == "" && !work.Has(st.Deleted, m) && (m != work.Need || !NeedOnTop(is, st)) {
			return true
		}
	}
	return false
}

// LeftBehind says whether an issue was read under an older Reading and
// left with nothing: lacking a section, and the role never named its code
// nor did anything on it; nothing on it waits on anyone — no proposal, no
// label of the role's, not set aside, no question to its reporter left
// unanswered, not split, not ready. A section a person deleted is theirs,
// not lacking. Read again once, a fix of the engine reaches it.
func LeftBehind(is forge.Issue, st *State, comments []string, role string) bool {
	if st == nil || st.Judged == "" || st.Rules >= Reading || len(st.Sources) > 0 || len(st.Did) > 0 || len(st.Done) > 0 ||
		st.Label != "" || st.Aside != "" || len(st.Proposed) > 0 || len(st.Split) > 0 || Accepted(is) || Readied(is) {
		return false
	}
	if e := ReadExchange(comments, role); e.Rounds > 0 && !e.Answered {
		return false
	}
	return lacking(is, st)
}

// heardAt is how many counted comments were written at or before when — a
// person taking the role's label off: what they said with it is part of
// their "not now". A time that does not read counts as before.
func heardAt(notes []forge.Note, is forge.Issue, when string) int {
	at, ok := readTime(when)
	n := 0
	for _, c := range Counted(notes, is) {
		if t, known := readTime(c.Created); !ok || !known || !t.After(at) {
			n++
		}
	}
	return n
}

// readTime reads a forge's time: RFC 3339, or a day.
func readTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, dateLayout} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ID is a pending proposal's key: its issue and kind, or the text an
// issue to open would be opened from.
func (q Pending) ID() string {
	if q.Key != "" {
		return q.Key
	}
	return fmt.Sprintf("%d/%s", q.Issue, q.Act)
}

// Undrafted says whether a proposal on an issue was recorded with its line
// alone, the act not kept — by an engine before acts were recorded: its
// issue is read again, and the act drafted then.
func (q Pending) Undrafted() bool { return q.Proposal == nil && q.Key == "" && q.Issue > 0 }

// Doable says whether the engine can do a proposal a person accepted: what
// it would do recorded, and not one only a person or the import does.
func (q Pending) Doable() bool {
	c := q.Proposal
	return c != nil && c.Do != "open" && !c.Spent && !c.Advice && !(c.Do == "milestone" && c.Milestone == "")
}

// Answer is a person's comment on an issue waiting on them, read as
// "revise" (ADR-0038): the issue read again with it, 👀 put on each, the
// drafts rewritten in place, one line in reply.
type Answer struct {
	Notes    []string `yaml:"notes,flow"` // the comments read, by the forge's id
	Who      string   `yaml:"who"`        // the last one's author
	Revision int      `yaml:"revision"`   // this revision's number, from 1
}

// Ledger is what the role holds, read from each open issue's state: the
// record it keeps there, as one; and, the first run after a report
// issue, that report's record, moved to the issues (ADR-0038).
type Ledger struct {
	Report int    // an open report issue of an earlier engine: its record read once, then it is closed
	Record Record // the issues' records, as one
	Broken error  // the old report's record does not read
	States map[int]*State
	Notes  map[int][]forge.Note
	// Aside are the issues a person took workline:proposed off since the
	// last run, without accepting: "not now", that issue only, until it
	// changes.
	Aside map[int]bool
	// Undone are the role's acts a person undid since the last run, other
	// than closings; Standing, those still watched (ADR-0026).
	Undone   []Undo
	Standing []Done
	// Own are the blockers the role set on each open issue: a depend's, a
	// split's after (ADR-0028).
	Own map[int][]int
	// Signs are what a person did that a run with no agent still writes:
	// a yes, an answer, a label taken off, an act undone, the report to
	// move.
	Signs []string
}

// Demoted are the kinds of act proposed on every issue: those a person
// undid at least max times, across the issues (UndoneMax).
func (l *Ledger) Demoted(max int) []string {
	return demoted(append(slices.Clone(l.Record.Undone), l.Undone...), l.Record.Wrong, max)
}

// demoted counts the acts undone, closings reopened among them, by kind:
// a kind undone max times or more is proposed everywhere.
func demoted(undone []Undo, wrong []Closing, max int) []string {
	if max <= 0 {
		max = UndoneMax
	}
	count := map[string]int{}
	for _, u := range undone {
		count[u.Act]++
	}
	for _, c := range wrong {
		count[c.Act]++
	}
	var out []string
	for _, kind := range ActKinds {
		if count[kind] >= max {
			out = append(out, kind)
		}
	}
	return out
}

// UndoneOn are the kinds of act a person undid on an issue: proposed
// there from then on, whatever the level (ADR-0038, amended).
func (l *Ledger) UndoneOn(id int) []string {
	var out []string
	for _, u := range append(slices.Clone(l.Record.Undone), l.Undone...) {
		if u.Issue == id && !slices.Contains(out, u.Act) {
			out = append(out, u.Act)
		}
	}
	for _, c := range l.Record.Wrong {
		if c.Issue == id && !slices.Contains(out, c.Act) {
			out = append(out, c.Act)
		}
	}
	return out
}

// Waiting are the open issues that wait on a person: the role's label on
// them, for a proposal or a draft of the role's, as Persist labels them —
// a question held for a later run, or a label left on nothing, waits on
// no one (#430).
func (l *Ledger) Waiting(open []forge.Issue) int {
	n := 0
	for _, is := range open {
		st := l.States[is.ID]
		if st == nil || st.Label == "" || l.Aside[is.ID] {
			continue
		}
		if len(ForPerson(st.Proposed)) > 0 || HasDraft(is.Body, st) && !Readied(is) {
			n++
		}
	}
	return n
}

// ReadLedger reads what the role holds on each open issue, from its state
// comment; the record of an earlier engine's report, the first time; the
// acts a person undid since. With scope, a run woken for those issues
// alone (ADR-0059): only theirs are read, a few calls rather than each
// open issue's (#804); the old report waits for a run on the whole
// backlog, as does what counts across the issues (Demoted).
func ReadLedger(f forge.Backlog, role string, open []forge.Issue, scope []int) (*Ledger, error) {
	l := &Ledger{States: map[int]*State{}, Notes: map[int][]forge.Note{}, Aside: map[int]bool{}}
	byID := map[int]forge.Issue{}
	for _, is := range open {
		if scope != nil && !slices.Contains(scope, is.ID) {
			continue
		}
		if is.Title == ReportTitle(role) {
			l.Report = is.ID
			continue
		}
		if Tracking(is, role) {
			continue // workline's own: nothing of the role's there (#429)
		}
		byID[is.ID] = is
		notes, err := f.Notes(forge.Target{Kind: "issue", ID: is.ID})
		if err != nil {
			return nil, err
		}
		l.Notes[is.ID] = notes
		st, found, err := ReadState(forge.Bodies(notes), role)
		if !found || err != nil {
			continue
		}
		l.States[is.ID] = st
		if aside, err := setAside(f, is, st); err != nil {
			return nil, err
		} else if aside {
			l.Aside[is.ID] = true
			l.Signs = append(l.Signs, fmt.Sprintf("#%d set aside", is.ID))
		}
		if err := pruneMoves(f, is, st); err != nil {
			return nil, err
		}
		l.add(is.ID, st)
		if Accepted(is) && (len(st.Proposed) > 0 || st.Label != "") {
			l.Signs = append(l.Signs, fmt.Sprintf("#%d accepted", is.ID))
		}
		if st.Closed != "" {
			l.Signs = append(l.Signs, fmt.Sprintf("#%d reopened", is.ID))
		}
		if st.Label != "" && Heard(st, len(Counted(notes, is))) < len(Counted(notes, is)) {
			l.Signs = append(l.Signs, fmt.Sprintf("#%d answered", is.ID))
		}
	}
	if l.Report != 0 {
		if err := l.readReport(f, role, byID); err != nil {
			return nil, err
		}
	}
	var err error
	if l.Standing, l.Undone, l.Own, err = findUndone(f, role, byID, l.Record.Done); err != nil {
		return nil, err
	}
	// A split's parent closed before its parts (#393): its state is not
	// among the open issues', yet the links it set among them are still
	// the role's own, read from it through a part that names it.
	for _, id := range closedParents(byID, l.Record.Done) {
		if _, err := closedSplit(f, role, byID, id, l.Own); err != nil {
			return nil, err
		}
	}
	for _, u := range l.Undone {
		l.Signs = append(l.Signs, fmt.Sprintf("#%d: %s undone", u.Issue, u.Act))
	}
	slices.Sort(l.Signs)
	l.Signs = slices.Compact(l.Signs)
	return l, nil
}

// pruneMoves takes off an issue's state the ready undo an earlier engine
// kept for a move of the line — workline's own account took the label
// off (MovedBack) —, the last one: no act a person undid, never counted
// again; the state is written so at the role's next write.
func pruneMoves(f forge.Backlog, is forge.Issue, st *State) error {
	if Readied(is) || !slices.ContainsFunc(st.Undone, func(u Undo) bool { return u.Act == "ready" }) {
		return nil
	}
	engine, err := MovedBack(f, is)
	if err != nil || !engine {
		return err
	}
	// The last one alone: kept for that move; a person's undo before it
	// stands.
	for i := len(st.Undone) - 1; i >= 0; i-- {
		if st.Undone[i].Act == "ready" {
			st.Undone = slices.Delete(st.Undone, i, i+1)
			break
		}
	}
	return nil
}

// setAside says whether a person took the role's label off an issue since
// the last run without accepting: "not now" (ADR-0038). A label a bot took
// off, as the forge says, is not a person's answer.
func setAside(f forge.Backlog, is forge.Issue, st *State) (bool, error) {
	if st.Label == "" || slices.Contains(is.Labels, st.Label) || Accepted(is) {
		return false, nil
	}
	events, err := f.LabelEvents(is.ID)
	if err != nil {
		return false, err
	}
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; e.Label == st.Label && !e.Added {
			return !e.Bot, nil
		}
	}
	return true, nil
}

// add puts an issue's record in the ledger's, each entry with its issue; a
// proposal set aside is a person's "not now": dropped.
func (l *Ledger) add(id int, st *State) {
	r := &l.Record
	if !l.Aside[id] {
		for _, q := range st.Proposed {
			q.Issue = id
			r.Proposed = append(r.Proposed, q)
		}
	}
	for _, d := range st.Done {
		d.Issue = id
		r.Done = append(r.Done, d)
	}
	for _, u := range st.Undone {
		u.Issue = id
		r.Undone = append(r.Undone, u)
	}
	for _, d := range st.Did {
		d.Issue = id
		r.Did = append(r.Did, d)
	}
	if st.Closed != "" {
		r.Closed = append(r.Closed, Closing{Issue: id, Act: st.Closed})
	}
}

// readReport reads the record an earlier engine kept on its report issue,
// once: each issue's part moves to that issue's state at the end of the
// run, and the report is closed (ADR-0038). Its ticks, its pause, its
// measure are not read: they lived on the report alone.
func (l *Ledger) readReport(f forge.Backlog, role string, open map[int]forge.Issue) error {
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: l.Report})
	if err != nil {
		return err
	}
	var old Record
	for i := len(notes) - 1; i >= 0; i-- {
		if !strings.Contains(notes[i].Body, RecordMarker(role)) {
			continue
		}
		text, ok := yamlBlock(notes[i].Body)
		if !ok {
			l.Broken = fmt.Errorf("no YAML block")
		} else if err := yaml.Unmarshal([]byte(text), &old); err != nil {
			l.Broken = err
		}
		break
	}
	if l.Broken != nil {
		return nil
	}
	l.Signs = append(l.Signs, fmt.Sprintf("#%d, the old report, to close", l.Report))
	r := &l.Record
	held := func(id int) bool { // the issue's state holds a record already: the report's is older
		st := l.States[id]
		return st != nil && (len(st.Proposed) > 0 || len(st.Done) > 0 || len(st.Did) > 0 || len(st.Undone) > 0 || st.Closed != "")
	}
	for _, q := range old.Proposed {
		if q.Issue > 0 && !held(q.Issue) && !l.Aside[q.Issue] {
			r.Proposed = append(r.Proposed, q)
		}
	}
	for _, d := range old.Done {
		if !held(d.Issue) {
			r.Done = append(r.Done, d)
		}
	}
	for _, u := range old.Undone {
		if !held(u.Issue) {
			r.Undone = append(r.Undone, u)
		}
	}
	for _, c := range old.Wrong { // a closing found wrong: undone, on its issue
		if !held(c.Issue) {
			r.Undone = append(r.Undone, Undo{Issue: c.Issue, Act: c.Act, Evidence: fmt.Sprintf("#%d reopened", c.Issue)})
		}
	}
	for _, d := range old.Did {
		if !held(d.Issue) {
			r.Did = append(r.Did, d)
		}
	}
	for _, c := range old.Closed {
		if !held(c.Issue) {
			r.Closed = append(r.Closed, c)
		}
	}
	return nil
}

// stateOf is what the plan holds for one issue, in its state's fields.
func (p *Plan) stateOf(id int, st *State) {
	r := p.Record
	st.Proposed, st.Done, st.Undone, st.Did = nil, nil, nil, nil
	for _, q := range r.Proposed {
		if q.Issue == id && q.Key == "" {
			q.Issue = 0
			st.Proposed = append(st.Proposed, q)
		}
	}
	for _, d := range r.Done {
		if d.Issue == id {
			d.Issue = 0
			st.Done = append(st.Done, d)
		}
	}
	for _, u := range r.Undone {
		if u.Issue == id {
			u.Issue = 0
			st.Undone = append(st.Undone, u)
		}
	}
	for _, c := range r.Wrong {
		if c.Issue == id {
			st.Undone = append(st.Undone, Undo{Act: c.Act, Evidence: fmt.Sprintf("#%d reopened", id), Day: today()})
		}
	}
	for _, d := range r.Did {
		if d.Issue == id {
			d.Issue = 0
			st.Did = append(st.Did, d)
		}
	}
	st.Closed = ""
	for _, c := range r.Closed {
		if c.Issue == id {
			st.Closed = c.Act
		}
	}
}

func today() string { return clock.Now().UTC().Format(dateLayout) }

// Persist writes what the run leaves on each issue, the backlog's record
// kept on the issues themselves rather than in a report: its record in its
// state comment, edited in place, since an edit mails nobody; the label
// workline:proposed on an issue waiting on a person, with a short new
// comment calling them by name, the only time the product owner mails
// anyone besides a question or a reply: the issue's author when a person,
// else the owner CODEOWNERS in repo names for the settings; the label off
// one that no longer waits, off one a person accepted; 👀 on a person's
// comments read, and one line in reply naming them.
// The old report, read this run, is closed with a link to the filter.
// Each write is idempotent: a resumed run writes the same.
func (p *Plan) Persist(f forge.Forge, role, repo string) error {
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil
	}
	ids := slices.Clone(p.Visit)
	for _, q := range p.Record.Proposed {
		ids = append(ids, q.Issue)
	}
	for _, c := range p.Record.Closed {
		ids = append(ids, c.Issue)
	}
	for _, d := range p.Record.Did {
		ids = append(ids, d.Issue)
	}
	for _, d := range p.Decisions {
		if d.Mode != Off && d.Act.Issue > 0 {
			ids = append(ids, d.Act.Issue)
		}
	}
	for id := range p.Answers {
		ids = append(ids, id)
	}
	for id := range p.Silent {
		ids = append(ids, id) // its state written by pre in this run, maybe
	}
	for id := range p.Held {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	proposed := ProposedLabel(f)
	var writes []stateWrite
	for _, id := range ids {
		if id <= 0 || id == p.Report {
			continue
		}
		is, err := f.Issue(id)
		if errors.Is(err, forge.ErrUnreachable) {
			return err
		}
		if err != nil {
			continue // gone from the forge since: deleted, moved
		}
		w := stateWrite{t: forge.Target{Kind: "issue", ID: id}}
		if is.Insider {
			w.who = is.Author
		}
		// Its comments read once: its state, its record of acts, its calls
		// and the state comment's address all read from them.
		notes, err := b.Notes(w.t)
		if err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
			return err
		}
		comments := forge.Bodies(notes)
		w.called = proposalsCalled(comments, role)
		st, found, err := ReadState(comments, role)
		if !found || err != nil {
			continue
		}
		w.st, w.before = st, FormatState(*st)
		k, err := forge.KeptRead(f, w.t, notes)
		if err != nil {
			return err
		}
		w.acts, w.link = recordLines(k, role), stateLink(f, w.t, k, notes, role)
		p.stateOf(id, st)
		if h, ok := p.Held[id]; ok {
			// Its ready held for a person's comment (#1331): those
			// comments unheard again, read once more by the next run.
			st.SetHeard(h[0], p.ledger.Notes[id], *is)
			st.AnswerHeld = h[1]
		}
		if p.scopeLost[id] {
			st.Dropped = BodyDigest(is.Body)
		} else if st.Dropped != "" && st.Dropped != BodyDigest(is.Body) {
			st.Dropped = ""
		}
		if why, ok := p.Silent[id]; ok {
			st.Silent = why
		} else if waits := strings.HasPrefix(st.Silent, NoTestSilent) && NoTestStands(*is, comments, role) ||
			HeldForScenarios(st.Silent) && unreadStill(*is, st); is.Closed || p.decidedOn(id) || p.Answers[id] != nil ||
			// Left for a person after "no test possible", or held for
			// scenarios no test can name: said until it is answered
			// (#815, #855).
			len(missingSections(*is, st)) == 0 && !waits {
			// Acted on, answered, or complete since: nothing left unsaid.
			st.Silent = ""
		}
		if err := linkComments(b, f, role, id, st); err != nil {
			return err
		}
		switch {
		case is.Closed:
			if st.Label != "" && slices.Contains(is.Labels, st.Label) {
				w.remove = append(w.remove, st.Label)
			}
			st.Label, st.Proposed = "", nil
		case st.Label != "" && !slices.Contains(is.Labels, st.Label) && !Accepted(*is) && p.SetAside[id]:
			// Taken off by a person: not now, this issue only, until it
			// changes (ADR-0038). What they wrote with it is heard: only a
			// comment after brings it back.
			n, err := heardWhenSetAside(b, *is, st)
			if err != nil {
				return err
			}
			st.Label, st.Proposed, st.Aside = "", nil, BodyDigest(is.Body)
			st.SetHeard(n, p.ledger.Notes[id], *is)
		case Accepted(*is) && p.Unaccepted[id] == "":
			// Their yes, on every plan: the role takes its label off itself.
			for _, l := range []string{st.Label, LabelProposed, scopedProposed} {
				if l != "" && slices.Contains(is.Labels, l) && !slices.Contains(w.remove, l) {
					w.remove = append(w.remove, l)
				}
			}
			st.Label = ""
		case Accepted(*is):
			// A yes dropped on a parent (#1208, #1213): taken off, and what
			// the issue holds proposed labelled as with no yes, a closing
			// proposed in this run among it.
			for _, l := range acceptedLabels {
				if slices.Contains(is.Labels, l) && !slices.Contains(w.remove, l) {
					w.remove = append(w.remove, l)
				}
			}
			fallthrough
		default:
			if st.Aside != "" && (BodyDigest(is.Body) != st.Aside || p.Answers[id] != nil || p.decidedOn(id)) {
				// The issue changed since, or a person's comment brought it
				// back and the run decided on it: proposed again.
				st.Aside = ""
			}
			waits := st.Aside == "" && (len(ForPerson(st.Proposed)) > 0 || (HasDraft(is.Body, st) && !Readied(*is)))
			switch {
			case waits && st.Label == "":
				w.wants = true // labelled below, within proposals-max
			case waits && !slices.Contains(is.Labels, st.Label):
				w.add = append(w.add, st.Label) // taken off by a bot, or lost: put back
			case !waits && st.Label != "":
				if slices.Contains(is.Labels, st.Label) {
					w.remove = append(w.remove, st.Label)
				}
				st.Label = ""
			}
		}
		if st.Label == "" {
			st.Call = 0 // no label, no call owed
		} else if n := st.Call - 1; n >= 0 && !slices.ContainsFunc(comments, func(c string) bool {
			return strings.Contains(c, proposalCallMarker(role, n))
		}) {
			// Labelled at a run that stopped before its call was posted (a
			// forge's outage, a rate limit): the call it owes, posted now.
			w.call, w.called = true, n
		}
		if !is.Closed && p.movedBack(id) {
			// Proposed to close as done, it is not ready (#2479): moved back
			// to refine once, here; the run's one comment says why, its
			// record of the move with it.
			if !slices.Contains(is.Labels, LabelToRefine) {
				w.add = append(w.add, LabelToRefine)
			}
			for _, l := range []string{LabelReady, LabelNeedsTests} {
				if slices.Contains(is.Labels, l) && !slices.Contains(w.remove, l) {
					w.remove = append(w.remove, l)
				}
			}
		}
		if !is.Closed && !HasDraft(is.Body, st) {
			// Its labels say what is true of it: no draft of the role's
			// left, no workline:draft; set aside, its body a person's, the
			// role's way to ready is off it too (ADR-0038).
			for _, l := range []string{LabelDraft, LabelToRefine} {
				if slices.Contains(is.Labels, l) && (l == LabelDraft || st.Aside != "") && !slices.Contains(w.remove, l) {
					w.remove = append(w.remove, l)
				}
			}
		}
		writes = append(writes, w)
	}
	if err := p.labelWithin(b, f, writes, proposed); err != nil {
		return err
	}
	for _, w := range writes {
		now := p.Records[w.t.ID]
		withActs := func(state string) string {
			// The records of the acts so far stay in the comment, this run's
			// after them.
			if all := append(slices.Clone(w.acts), now...); len(all) > 0 {
				// After the first paragraph: the comment still starts with
				// what it says to a person, and ends with the hidden state.
				head, rest, ok := strings.Cut(state, "\n\n")
				if !ok {
					return state + "\n\n" + strings.Join(all, "\n")
				}
				return head + "\n\n" + strings.Join(all, "\n") + "\n\n" + rest
			}
			return state
		}
		// The state comment is edited in place, which mails nobody: a
		// proposal starting to wait is a call of its own, below
		// (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3).
		if after := FormatState(*w.st); after != w.before || len(now) > 0 {
			if err := f.Sticky(w.t, withActs(after), StateMarker(role), false); err != nil {
				return err
			}
		}
		if len(w.add) > 0 || len(w.remove) > 0 {
			if err := f.Label(w.t, w.add, w.remove); err != nil {
				return err
			}
		}
		if w.call {
			// Whom the call names: who may answer it, the issue's author
			// when a person of the project; else the owner of the
			// settings, never an outsider, who cannot label it.
			who := w.who
			if !forge.Person(f, who) {
				who = forge.SettingsOwner(f, repo)
			}
			if err := forge.CallLinked(f, w.t, who, w.st.calls(who != ""), proposalCallMarker(role, w.called), StateMarker(role), w.link); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedKeys(p.Answers) {
		a := p.Answers[id]
		for _, n := range a.Notes {
			if err := b.React(id, n, forge.Eyes); err != nil {
				return err
			}
		}
		if len(a.Notes) == 0 {
			continue
		}
		if err := f.Comment(forge.Target{Kind: "issue", ID: id}, Inert(p.reply(id, a)), forge.Marker(role+"/reply="+a.Notes[len(a.Notes)-1])); err != nil {
			return err
		}
	}
	if p.Report != 0 && p.Moved {
		where := forge.LabelFilter(f, proposed)
		if where == "" {
			where = "the issues bearing the label `" + proposed + "`"
		} else {
			where = fmt.Sprintf("[the issues bearing `%s`](%s)", proposed, where)
		}
		say := fmt.Sprintf("The %s keeps no report any more: what it proposes is on each issue, under its one comment there, and what waits on you is %s. Each night's summary is in the CI job's summary. What this report recorded moved to each issue.", strings.ReplaceAll(role, "-", " "), where)
		if err := f.Comment(forge.Target{Kind: "issue", ID: p.Report}, say, forge.Marker(role+"/moved")); err != nil {
			return err
		}
		if err := b.Close(p.Report, 0); err != nil {
			return err
		}
	}
	return nil
}

// stateWrite is what Persist writes on one issue: its state, as read and
// as left, the labels it adds and takes off; wants: a proposal starts
// waiting on a person, labelled within proposals-max; call: labelled, a
// new comment names the person it waits on (who, the issue's author when
// one of the project), the called-th of the issue: owed by the label in
// its state (State.Call) until a comment holds it.
type stateWrite struct {
	t           forge.Target
	st          *State
	before      string
	acts        []string // the records of acts the state comment holds
	add, remove []string
	wants, call bool
	who, link   string // link: the state comment's address
	called      int
}

// proposalCallMarker is the marker of the n-th call for a proposal on an
// issue (`call=<role>/proposed <n>`): numbered, so that a forge, which
// posts no second comment carrying a marker, posts a proposal waiting
// again after it was answered or set aside.
func proposalCallMarker(role string, n int) string {
	return forge.CallMarker(fmt.Sprintf("%s/proposed %d", role, n))
}

// proposalsCalled is how many calls for a proposal the comments hold.
func proposalsCalled(comments []string, role string) int {
	n := 0
	for _, c := range comments {
		n += strings.Count(c, strings.TrimSuffix(proposalCallMarker(role, 0), "0 -->"))
	}
	return n
}

// calls is a call's text for a proposal starting to wait on a person
// (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md,
// §3): what waits on their answer, and the answers they may give; named
// says a person is named before it.
func (s State) calls(named bool) string {
	var says []string
	for _, q := range ForPerson(s.Proposed) {
		if q.Proposal != nil {
			says = append(says, strings.TrimSuffix(strings.TrimSpace(offer(*q.Proposal)), "."))
		} else if q.Line != "" {
			says = append(says, strings.TrimSuffix(q.Line, "."))
		}
	}
	lead := "the product owner's drafts in this issue wait on your answer."
	if len(says) > 0 {
		lead = "the product owner proposes, and waits on your answer: " + strings.Join(says, "; ") + "."
	}
	if !named {
		lead = strings.ToUpper(lead[:1]) + lead[1:]
	}
	return Inert(strings.ReplaceAll(lead, "```", "'''") + "\n\n" + s.answers())
}

// labelWithin puts the role's label on the issues whose proposal starts
// waiting on a person while fewer than proposals-max wait (#428): those
// the run decided on first, then by number. The others wait for room,
// their proposal kept, said, and are labelled at a later run: past the
// cap the role slows down, never piles up (ADR-0038). An issue labelled
// that the summary names nowhere yet is named.
func (p *Plan) labelWithin(b forge.Backlog, f forge.Forge, writes []stateWrite, proposed string) error {
	var want []*stateWrite
	waiting := p.Elsewhere
	for i := range writes {
		switch w := &writes[i]; {
		case w.wants:
			want = append(want, w)
		case w.st.Label != "":
			waiting++
		}
	}
	slices.SortStableFunc(want, func(a, c *stateWrite) int {
		switch da, dc := p.decidedOn(a.t.ID), p.decidedOn(c.t.ID); {
		case da && !dc:
			return -1
		case dc && !da:
			return 1
		}
		return a.t.ID - c.t.ID
	})
	most := p.ProposalsMax
	if most <= 0 {
		most = ProposalsMax
	}
	for i, w := range want {
		where := fmt.Sprintf("#%d", w.t.ID)
		if waiting+i >= most {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "proposal-held", Level: "info", Where: where,
				Message: fmt.Sprintf("waits on a person, not labelled yet: %d issues wait already, the most allowed (proposals-max: %d); labelled once fewer wait", most, most)})
			continue
		}
		if i == 0 {
			if err := b.EnsureLabel(proposed, "fbca04", proposedSays(AcceptedLabel(f))); err != nil {
				return err
			}
		}
		w.add, w.st.Label = append(w.add, proposed), proposed
		// An edit mails nobody, a new comment whoever follows the issue:
		// the state comment is edited, never posted anew, and a short new
		// comment names the person the proposal waits on. The state comment
		// was once deleted and posted anew each time a proposal started
		// waiting, mailing the whole state to whoever followed the issue;
		// now only a question or a proposal to answer mails anyone.
		// The call owed is written in the state with the label, before
		// either: a run stopped before the call posts it at the next.
		w.call, w.st.Call = true, w.called+1
		if !slices.ContainsFunc(p.Findings, func(x verdict.Finding) bool {
			return x.Where == where && (x.Rule == "proposed" || x.Rule == "done" || x.Rule == "done-as-accepted")
		}) {
			p.Findings = append(p.Findings, verdict.Finding{Rule: "proposed", Level: "info", Where: where, Message: w.st.waitsOn()})
		}
	}
	return nil
}

// waitsOn says what an issue newly labelled waits on a person for, in the
// summary: what it proposes, or the drafts in it.
func (s State) waitsOn() string {
	var says []string
	for _, q := range ForPerson(s.Proposed) {
		if q.Proposal != nil {
			says = append(says, strings.TrimSuffix(strings.TrimSpace(offer(*q.Proposal)), "."))
		} else if q.Line != "" {
			says = append(says, strings.TrimSuffix(q.Line, "."))
		}
	}
	if len(says) == 0 {
		return "its drafts wait on your answer."
	}
	return "waits on your answer: " + strings.Join(says, "; ") + "."
}

// linkComments links each line of this run's that says the role wrote to
// the issue's reporter to that comment, now posted: its address on the
// forge, or "in the comment below" when the forge gives none or its
// comments do not read; an unreachable forge stops the run.
func linkComments(b forge.Backlog, f forge.Forge, role string, id int, st *State) error {
	var notes []forge.Note
	read := false
	for i := range st.Did {
		d := &st.Did[i]
		if d.to == nil || !strings.Contains(d.Line, Below) {
			continue
		}
		if !read {
			var err error
			notes, err = b.Notes(forge.Target{Kind: "issue", ID: id})
			if errors.Is(err, forge.ErrUnreachable) {
				return err
			}
			// Not read otherwise: the line stays "in the comment below",
			// still true, and the other issues' states are written.
			read = true
		}
		for k := len(notes) - 1; k >= 0; k-- {
			if !strings.Contains(notes[k].Body, d.to.marker(role)) {
				continue
			}
			if url := forge.CommentLink(f, id, notes[k].ID); url != "" {
				d.Line = strings.Replace(d.Line, Below, "[in this comment]("+url+")", 1)
			}
			break
		}
	}
	return nil
}

// heardWhenSetAside is how many counted comments the role takes as heard
// when it records an issue set aside: those written up to the moment the
// label came off, as the forge's events say — never fewer than it read.
func heardWhenSetAside(b forge.Backlog, is forge.Issue, st *State) (int, error) {
	notes, err := b.Notes(forge.Target{Kind: "issue", ID: is.ID})
	if err != nil {
		return 0, err
	}
	events, err := b.LabelEvents(is.ID)
	if err != nil {
		return 0, err
	}
	when := ""
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; e.Label == st.Label && !e.Added {
			when = e.Created
			break
		}
	}
	return max(heardAt(notes, is, when), Heard(st, len(Counted(notes, is)))), nil
}

// decidedOn says whether the run decided an act on an issue, done or
// proposed.
// movedBack says whether the engine moves an issue back to refine in this
// run beside a close it proposes as done (#2479): no act of the agent's,
// so no intention applies it; Persist does.
func (p *Plan) movedBack(id int) bool {
	return slices.ContainsFunc(p.Decisions, func(d Decision) bool {
		return d.Index < 0 && d.Mode == Act && d.Act.Do == "unready" && d.Act.Issue == id
	})
}

func (p *Plan) decidedOn(id int) bool {
	return slices.ContainsFunc(p.Decisions, func(d Decision) bool { return d.Act.Issue == id && d.Mode != Off })
}

// sortedKeys are a map's issue numbers, lowest first.
func sortedKeys[V any](m map[int]V) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// reply is the role's one line to a person's comments it read: what it
// revised, or that nothing changed.
func (p *Plan) reply(id int, a *Answer) string {
	var did []string
	for _, d := range p.Decisions {
		if d.Act.Issue != id || d.Mode == Off {
			continue
		}
		switch {
		case d.Mode == Act && d.Act.Do == "refine" && !d.Act.ToReporter:
			names := slices.DeleteFunc(slices.Clone(d.Act.Added), func(n string) bool { return n == DescriptionName })
			line := "rewrote " + and(names) + " in place"
			if len(names) < len(d.Act.Added) {
				line += ", its text on top taken into the " + work.Name(work.Need)
			}
			did = append(did, line)
		case d.Mode == Act:
			did = append(did, strings.TrimSuffix(describe(d.Act, "Closed"), "."))
		case d.Mode == Propose:
			did = append(did, "proposes: "+strings.TrimSuffix(offer(d.Act), "."))
		}
	}
	who := ""
	if a.Who != "" {
		who = "@" + a.Who + ", "
	}
	if len(did) == 0 {
		return fmt.Sprintf("%sread (revision %d of %d): nothing changed; its comment above still says what it proposes.", who, a.Revision, p.revisionsMax())
	}
	return fmt.Sprintf("%sread (revision %d of %d): %s.", who, a.Revision, p.revisionsMax(), strings.Join(did, "; "))
}

// revisionsMax is how many times the role revises its drafts for a
// person's comments: the rounds (acts.ask.rounds) less the first draft.
func (p *Plan) revisionsMax() int { return max(1, RoundsMax(p.settings)-1) }

// RevisionsMax is the same, from the settings.
func RevisionsMax(settings map[string]Setting) int { return max(1, RoundsMax(settings)-1) }

// proposedSays is the description of the label workline:proposed, as the
// forge's list shows it: 100 characters at most, GitHub's limit.
func proposedSays(accepted string) string {
	return "The product owner proposes here: " + accepted + " to agree, a comment to revise, off for not now"
}

// slashLine is a line a GitLab quick action would run: a `/word` at its
// start.
var slashLine = regexp.MustCompile(`(?m)^(\s*)/`)

// Inert is a text the role writes on a forge with every line that starts
// with `/` escaped, outside fenced code: GitLab runs a quick action at a
// line's start when a comment or a description is written, and when it is
// edited (ADR-0038). The escape shows as the `/` it was.
func Inert(text string) string {
	lines := strings.Split(text, "\n")
	fence := 0 // the backticks of the fenced block the line is in; 0 outside
	for i, l := range lines {
		t := strings.TrimSpace(l)
		n := len(t) - len(strings.TrimLeft(t, "`"))
		indent := len(strings.ReplaceAll(l[:len(l)-len(strings.TrimLeft(l, " \t"))], "\t", "    "))
		switch {
		case indent > 3:
			// Indented code, or a line inside a fenced block: never a
			// fence (CommonMark).
		case fence == 0 && n >= 3 && !strings.Contains(t[n:], "`"):
			// A fence opens only with no backtick after it: "```x```" is
			// inline code, its line text like any other.
			fence = n
			continue
		case fence > 0 && n >= fence && strings.Trim(t, "`") == "":
			fence = 0
			continue
		}
		if fence == 0 {
			lines[i] = slashLine.ReplaceAllString(l, `$1\/`)
		}
	}
	return strings.Join(lines, "\n")
}

// recordLines are the lines of an act's record in the role's state
// comment, the hidden lines the apply step writes: read only from the
// comment workline's own account wrote and no one else edited last. A line
// in another's comment is never carried over.
func recordLines(k forge.Kept, role string) []string {
	c, ok := k.Last(StateMarker(role))
	if !ok {
		return nil
	}
	var out []string
	for _, l := range strings.Split(c, "\n") {
		if strings.HasPrefix(l, "<!-- workline:act ") {
			out = append(out, l)
		}
	}
	return out
}

// stateLink is the address of the role's state comment on t, among its
// notes, for a call to link: "" when the forge has none, or the last one
// is not workline's own — a forge that edits only its author's posts
// workline's after it, the call then saying it is above.
func stateLink(f forge.Forge, t forge.Target, k forge.Kept, notes []forge.Note, role string) string {
	for i := len(notes) - 1; i >= 0; i-- {
		if !strings.Contains(notes[i].Body, StateMarker(role)) {
			continue
		}
		if !k.Wrote(notes[i]) {
			return ""
		}
		return forge.CommentLink(f, t.ID, notes[i].ID)
	}
	return ""
}
