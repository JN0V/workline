package line

// An issue left unrefined (ADR-0059, amended for #951; ADR-0078): the
// product owner read it in refine, on its body as it is, and left it
// lacking a section — nothing drafted nor asked, nothing waiting on a
// person. Its run is not "acted": the line wakes it again only when its
// state names code its last read was not given (#980). Read again on the
// same text and code, it would get the same: the issue waits on its
// reporter instead, the product owner's own note its reason, never
// Blocked. A change to its text, or a comment, wakes the product owner.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
)

// unrefinedWhy opens the reason the line gave an issue it blocked for
// being left unrefined, before such an issue waited on its reporter: its
// record says so when it is read again (#1206).
const unrefinedWhy = "the product owner read it"

// unrefinedBlock says whether the line blocked the issue of rec from
// refine for being left unrefined, not on a run's size: the block a
// rewrite of its text lifts (#1206).
func unrefinedBlock(rec Record) bool {
	return rec.State == BlockedState && rec.From == refineState && rec.SizeOf == "" && rec.Backstop == 0 && strings.HasPrefix(rec.Why, unrefinedWhy+" ")
}

// unrefined says what an issue in refine lacks when the product owner's
// last read of its body left it so, nothing waiting on a person: ""
// when it was not read on this body, is complete, or waits on a person —
// a question, drafts, a proposal, a split, a person's comment, set aside.
// sources: the code its state names now, the next read's.
func unrefined(is forge.Issue, notes []forge.Note) (lacks string, sources []string) {
	st, found, err := backlog.ReadState(forge.Bodies(notes), backlog.Keeper)
	if !found || err != nil || st.Body == "" || st.Body != backlog.BodyDigest(is.Body) {
		return "", nil // not read on this body: its first read is due, or a person's change
	}
	if st.Label != "" || st.Left != "" || st.Aside != "" || len(st.Split) > 0 || backlog.Readied(is) || backlog.HasDraft(is.Body, st) {
		return "", nil
	}
	if len(backlog.Unheard(st, notes, is)) > 0 {
		return "", nil // a person wrote since its read: theirs is read next
	}
	if _, asked := backlog.Unanswered(notes, backlog.Keeper, is); asked {
		return "", nil // its question waits on its reporter: the delay wakes it (ADR-0060)
	}
	missing := backlog.Missing(is, st)
	if len(missing) == 0 {
		return "", nil
	}
	return strings.Join(missing, ", "), st.Sources
}

// unreadBody says whether the product owner's state on an issue says it
// never read it (#1041): no state, or one never judged, no body read.
// The line woke it, so that run read nothing — an import left for the
// catch-up (#1036) —: not acted. A state that does not read is the
// role's to say (state-broken).
func unreadBody(notes []forge.Note) bool {
	st, found, err := backlog.ReadState(forge.Bodies(notes), backlog.Keeper)
	if err != nil {
		return false
	}
	return !found || st.Judged == "" && st.Body == ""
}

// commentsUnheard is how many of a person's comments issue is holds
// (backlog.Counted), and whether the product owner's state says it has
// not read them all (#1331): an answer to the reviewer's question, or to
// its own. No state: none unheard, its first read due anyway.
func commentsUnheard(is forge.Issue, notes []forge.Note) (int, bool) {
	counted, unheard, _ := commentsHeld(is, notes)
	return counted, unheard
}

// oldRecord says whether the record and the product owner's state both
// come from before the comments were counted by which (#1346): neither
// holds a `heard`. Their comments were read; no wake for them.
func oldRecord(comments []string, rec Record) bool {
	st, found, err := backlog.ReadState(comments, backlog.Keeper)
	return found && err == nil && st.Heard == nil && st.Comments > 0 && rec.Heard == 0
}

// commentsLast is the id of the last comment that counts.
func commentsLast(is forge.Issue, notes []forge.Note) string {
	c := backlog.Counted(notes, is)
	return backlog.LastID(c, len(c))
}

// commentsHeld is commentsUnheard, and whether the product owner's last
// run held its `ready` for those comments, nothing of them written into
// the spec (#1331): they are read once more.
func commentsHeld(is forge.Issue, notes []forge.Note) (counted int, unheard, held bool) {
	all := backlog.Counted(notes, is)
	counted = len(all)
	st, found, err := backlog.ReadState(forge.Bodies(notes), backlog.Keeper)
	if !found || err != nil {
		return counted, false, false
	}
	unheard = backlog.HeardIn(st, all) < counted
	return counted, unheard, unheard && st.AnswerHeld == counted
}

// noTestUnsettled says whether the product owner left an issue in refine
// for a person after the tester's "no test possible" (#1053): its word
// on it says so, and that "no test possible" still stands on its text,
// no proof picked. The tester's reason, one line.
func noTestUnsettled(is forge.Issue, comments []string) (string, bool) {
	st, found, err := backlog.ReadState(comments, backlog.Keeper)
	if !found || err != nil || !strings.HasPrefix(st.Silent, backlog.NoTestSilent) || !backlog.NoTestStands(is, comments, backlog.Keeper) {
		return "", false
	}
	reason, _, _ := backlog.NoTest(comments)
	return strings.Join(strings.Fields(reason), " "), true
}

// givenKey is what Record.Given keeps of the code a read is given: its
// sources, sorted, one a line (no path holds a newline), "-" for none.
func givenKey(sources []string) string {
	if len(sources) == 0 {
		return "-"
	}
	s := slices.Clone(sources)
	slices.Sort(s)
	return strings.Join(s, "\n")
}

// givenNow is the code the product owner's state names on an issue, as
// Record.Given keeps it: "" when its state does not read.
func givenNow(comments []string) string {
	st, found, err := backlog.ReadState(comments, backlog.Keeper)
	if err != nil {
		return ""
	}
	if !found {
		return givenKey(nil)
	}
	return givenKey(st.Sources)
}

// unrefinedWaits is the line's word on an issue left lacking sections
// that is not woken again (ADR-0078): it waits on its reporter, named,
// the product owner's note on it the reason; "" when it lacks none.
func unrefinedWaits(is forge.Issue, notes []forge.Note) string {
	who, why := waitsOn(is, notes)
	if why == "" {
		return ""
	}
	return "waits on " + who + ": " + why
}

// waitsOn is whom an issue left lacking sections waits on, its reporter
// named, and why: the product owner's note on it, or what it lacks; why
// is "" when it lacks none.
func waitsOn(is forge.Issue, notes []forge.Note) (who, why string) {
	st, found, err := backlog.ReadState(forge.Bodies(notes), backlog.Keeper)
	if err != nil || !found {
		st = nil
	}
	lacks := strings.Join(backlog.Missing(is, st), ", ")
	if lacks == "" {
		return "", ""
	}
	who = waitsWho(is)
	why = fmt.Sprintf("the product owner read it and its run wrote no draft nor question; %s", noText(lacks))
	if st != nil && st.Silent != "" {
		why = "the product owner read it: " + st.Silent
	}
	return who, why
}

// waitsWho names whom an issue waits on: its reporter, or a person of the
// project for a role's or a bot's issue (#429); named, never called.
func waitsWho(is forge.Issue) string {
	if a := strings.TrimPrefix(is.Author, "@"); a != "" && !backlog.Bot(a) {
		return "its reporter (" + a + ")"
	}
	return "a person of the project"
}

// idleWaits is the line's word on a complete issue the product owner read
// on the same text, code and comments and moved nowhere (ADR-0078): it had
// nothing to add, so it waits on its reporter, never Blocked.
func idleWaits(is forge.Issue) string {
	return "waits on " + waitsWho(is) + ": the product owner read it as it is, complete, and neither readied it nor asked anything; its note, if any, is on the issue"
}

// unrefinedSaid is the line's word on the issue, after the product
// owner's run left it waiting on its reporter: "" when it does not, or
// the line wakes it again for code it named.
func unrefinedSaid(is forge.Issue, notes []forge.Note, rec Record) string {
	lacks, sources := unrefined(is, notes)
	if lacks == "" {
		return ""
	}
	if _, again := refineAgain(rec, lacks, sources); again != "" {
		return ""
	}
	who, why := waitsOn(is, notes)
	if why == "" {
		return ""
	}
	return backlog.Said("workline's line", "waits on "+who+" on this issue", why,
		"a person completes it, or answers in a comment: the product owner reads it again then")
}

// refineAgain is the record of an issue woken again for being left
// unrefined, its state naming code its last read was not given (#980),
// and what the line says of it; "" when that code is the same: read
// again, it would get the same, and it waits on its reporter.
func refineAgain(rec Record, lacks string, sources []string) (Record, string) {
	if rec.Given != "" && rec.Given == givenKey(sources) {
		return rec, ""
	}
	return rec, fmt.Sprintf("the product owner's last read wrote no draft nor question, and %s: woken again, with the code its state names now", noText(lacks))
}

// noText says what the engine reads of the sections named: a fact of the
// body's headings, never that the issue lacks its need: the engine states facts only.
func noText(sections string) string {
	return "its body holds no text under a heading named " + sections
}
