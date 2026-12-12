// Package testmark is what the tester leaves on the forge that the line,
// the engine and other roles read: its branches, its subjects, its
// objections' threads, its refusal, its proof (ADR-0070 §6 e). The tester
// writes with the same words.
package testmark

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// The tester's branches: an issue's tests, one an issue
// (workline/tester/issue-<n>), a folder curated.
const (
	TestsBranch  = "workline/tester/issue-"
	CurateBranch = "workline/tester/" + CurateKey
)

// BranchIssue is the issue a tester's branch is for, 0 when the branch
// is not one.
func BranchIssue(branch string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(branch, TestsBranch))
	if !strings.HasPrefix(branch, TestsBranch) || err != nil || n <= 0 {
		return 0
	}
	return n
}

// TestsSubject and CurateSubject open the subjects of the tester's
// commits of its tests and of a removal: its merge request's title.
const (
	TestsSubject  = "test: the acceptance tests of #"
	CurateSubject = "test: curate "
)

// IsAnswered says whether a comment is the tester's answer to an objection.
func IsAnswered(body string) bool { return strings.Contains(body, AnswerMark) }

// ObjectionWord opens an objection's first comment.
const ObjectionWord = "workline:objection"

// The tester's own comments in a thread carry AnswerMark, a person's turn
// PersonMark, an objection it could not read UnreadMark (the builder's
// turn, not an answer counted): workline's own account may write for
// other roles too.
var (
	AnswerMark = forge.Marker("tester-answer")
	PersonMark = forge.Marker("tester-person-decides") // before ADR-0059: read, never written
	// SettleMark: past the tester's answers, the product owner settles
	// (ADR-0059, decision 6); BlockedMark: past it, the issue Blocked.
	SettleMark  = forge.Marker("tester-product-owner-settles")
	BlockedMark = forge.Marker("tester-objection-blocked")
	UnreadMark  = forge.Marker("tester-unreadable")
)

// ObjectionsWait says whether one of a Draft's conversations on a line is
// an objection the tester has not answered, settled nor blocked (#1265):
// what wakes its answer run where no forge's job does, the local forge's
// reconcile. The run reads them again, who wrote each among them.
func ObjectionsWait(threads []forge.Thread) bool {
	return slices.ContainsFunc(threads, ObjectionWaits)
}

// ObjectionWaits says whether one conversation on a line is an objection
// the tester has not answered, settled nor blocked.
func ObjectionWaits(t forge.Thread) bool {
	return OpenObjection(t) && !IsTesters(t.Comments[len(t.Comments)-1].Body)
}

// OpenObjection says whether a conversation on a line is an objection,
// the builder's or a person's (PersonsThread), not resolved.
func OpenObjection(t forge.Thread) bool {
	return !t.Resolved && len(t.Comments) > 0 && (strings.HasPrefix(strings.TrimSpace(t.Comments[0].Body), ObjectionWord) || PersonsThread(t, AnyWriter))
}

// RefusedWord opens the tester's reply in an objection's thread when the
// engine refused its answer: the objection goes on, the reply says.
const RefusedWord = "**The answer is refused**"

// LacksCode is the act an answer records (Answered) when the tester says
// it lacks code to keep or rewrite its test.
const LacksCode = "lacks-code"

// LeftOpen says whether the tester's word last in an open objection's
// thread answered nothing the builder can take (#2590): its answer
// refused, or code it lacks. Neither side runs again on it: the line runs
// the tester's answer on the builder's word only, and the builder's round
// on a test kept or rewritten. A settle, a block or a form asked again is
// not one: the product owner's turn, a person's already asked, the
// builder's.
func LeftOpen(t forge.Thread) bool {
	if !OpenObjection(t) {
		return false
	}
	body := t.Comments[len(t.Comments)-1].Body
	if !IsAnswered(body) || slices.ContainsFunc([]string{SettleMark, PersonMark, BlockedMark, UnreadMark}, func(m string) bool { return strings.Contains(body, m) }) {
		return false
	}
	if strings.HasPrefix(strings.TrimSpace(body), RefusedWord) {
		return true
	}
	a, ok := ReadAnswered(body)
	return ok && a.Act == LacksCode
}

// DecideAsk is what a call to a person on an objection asks, after the
// person it names: the tester's on a blocked one, the line's on a silent
// one (#2590).
const DecideAsk = "please decide whether the test is kept or changed"

// CallKey is the sticky key, the tester's, of the call to a person on an
// objection's thread: one a thread, on its issue.
func CallKey(thread string) string { return "objection-call-" + thread }

// CallMarker is the hidden mark of that call on the issue.
func CallMarker(thread string) string { return forge.Marker("sticky=tester/" + CallKey(thread)) }

// Silence is how long an objection's thread waits with no word on either
// side, its answer already run, before the line asks a person (#2590).
const Silence = 24 * time.Hour

// testersMarks are the marks of the tester's own comments in a thread.
var testersMarks = []string{AnswerMark, UnreadMark, SettleMark, PersonMark, BlockedMark}

// IsTesters says whether a comment in an objection's thread is the
// tester's word: an answer, a form asked again, a settle, a block.
func IsTesters(body string) bool {
	return slices.ContainsFunc(testersMarks, func(m string) bool { return strings.Contains(body, m) })
}

// LastWord is when the last comment of an objection's thread was written,
// on either side; false when the forge does not say.
func LastWord(t forge.Thread) (time.Time, bool) {
	if len(t.Comments) == 0 {
		return time.Time{}, false
	}
	return When(t.Comments[len(t.Comments)-1])
}

// When is when a comment was written, as its forge says it (RFC 3339 or
// YYYY-MM-DD); false when the forge does not say.
func When(n forge.Note) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, n.Created); err == nil {
		return at, true
	}
	at, err := time.Parse(time.DateOnly, n.Created)
	return at, err == nil
}

// LastCall is the last comment among notes, an issue's, carrying the call
// to a person on the objection's thread (CallMarker): the tester's on a
// block, the line's on a silence; false when there is none.
func LastCall(notes []forge.Note, thread string) (forge.Note, bool) {
	marker := CallMarker(thread)
	for _, n := range slices.Backward(notes) {
		if strings.Contains(n.Body, marker) {
			return n, true
		}
	}
	return forge.Note{}, false
}

var (
	whyLine = regexp.MustCompile(`(?im)^\s*(?:[-*+]\s+)?\**\s*why\s*\**\s*:\s*\**`)
	marks   = regexp.MustCompile(`(?s)<!-- workline:.*?-->`)
)

// Words are an objection's thread's words as a person reads them, its
// marks out: the objection (its why, else its first comment), the
// tester's last answer, and the builder's last word when it came after
// that answer; "" for one not there.
func Words(t forge.Thread) (objection, answer, again string) {
	if len(t.Comments) == 0 {
		return "", "", ""
	}
	clean := func(s string) string { return strings.TrimSpace(marks.ReplaceAllString(s, "")) }
	first := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t.Comments[0].Body), ObjectionWord))
	if loc := whyLine.FindStringIndex(first); loc != nil {
		first = first[loc[1]:]
	}
	objection = clean(first)
	for _, c := range t.Comments[1:] {
		switch {
		case IsTesters(c.Body):
			answer, again = clean(c.Body), ""
		case strings.TrimSpace(c.Body) != "":
			again = clean(c.Body)
		}
	}
	return objection, answer, again
}

// PersonsThread says whether a conversation on a line was opened by a
// person of the project (#1358): a review comment on the Draft, no
// objection's form, not the engine's own: one wrote says workline's own
// account wrote, holding a marker (forge.Engines). A person's quoting a
// marker's name is a person's (#2669). The tester reads it as a test
// missing, naming no scenario.
func PersonsThread(t forge.Thread, wrote func(forge.Note) bool) bool {
	if len(t.Comments) == 0 {
		return false
	}
	c := t.Comments[0]
	body := strings.TrimSpace(c.Body)
	return c.Insider && !c.Bot && body != "" && !strings.HasPrefix(body, ObjectionWord) && !forge.Engines(wrote, c)
}

// AnyWriter is the wrote of PersonsThread where who wrote a comment is
// not read: every comment holding a marker is taken for the engine's, by
// its text alone.
func AnyWriter(forge.Note) bool { return true }

// CurateKey opens the key of a curator's merge request, one a folder
// (workline/tester/curate-<folder>).
const CurateKey = "curate-"

// What the tester says, in its one comment on an issue, when it writes
// no tests for it: before asking the agent, or after.
const (
	RefusedPre = "writes no tests for this issue yet"
	RefusedRun = "wrote no tests for this issue this run"
)

// Refused is why the tester's last word on an issue refused it, read from
// its one comment there; "" when that word is another, or there is none.
// An issue waiting for its tests that the tester refused is blocked by
// the line, never left as acted (#794).
func Refused(comments []string) string {
	sticky := forge.Marker("sticky=tester/issue")
	for _, c := range slices.Backward(comments) {
		if !strings.Contains(c, sticky) {
			continue
		}
		if !strings.Contains(c, "**The tester** "+RefusedRun) && !strings.Contains(c, "**The tester** "+RefusedPre) {
			return ""
		}
		_, why, ok := strings.Cut(c, "- **Why**: ")
		if why, _, _ = strings.Cut(why, "\n"); !ok || strings.TrimSpace(why) == "" {
			return "the tester wrote no tests for it"
		}
		return strings.TrimSuffix(strings.TrimSpace(why), ".")
	}
	return ""
}

// ReadProof is the kind an issue is proved by in place of a Draft: the
// tester's, or the product owner's after "no test possible".
func ReadProof(comments []string) (record.Proof, bool) {
	if p, ok := record.ReadProof(comments, "product-owner"); ok {
		return p, true
	}
	return record.HandedOver(comments) // no acceptance test applies: the developer goes on (#1941)
}

// Untested says whether a ready issue still waits for its tests (#788):
// labelled workline:ready from before the line of states, its Validation
// naming scenarios, no Draft of its tests open (drafts: the tester's open
// branches), no proof kind recorded, not claimed nor blocked. The product
// owner's ready, keeping it, sends it to its tests.
func Untested(is forge.Issue, comments, drafts []string) bool {
	if !slices.Contains(is.Labels, record.LabelReady) || slices.Contains(is.Labels, record.LabelNeedsTests) ||
		slices.Contains(is.Labels, record.LabelBlocked) || record.Parked(is) || slices.Contains(is.Labels, "workline:developing") ||
		slices.Contains(drafts, TestsBranch+fmt.Sprint(is.ID)) {
		return false
	}
	if _, ok := ReadProof(comments); ok {
		return false
	}
	return len(worktext.Scenarios(worktext.ByMeaning(is.Body)[worktext.Validation].Text)) > 0
}

// TesterAnswerKey starts the sticky key of the tester's answer to a
// test finding, on the pull request whose review found it, its thread's
// id after it (#1265).
const TesterAnswerKey = "tester-answer-"
