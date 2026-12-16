package record

// A spec read before it is built, on the forge (ADR-0020, #128): the
// reviewer reads an issue the product owner refined and keeps what it found
// in one comment on that issue; the product owner's `ready` reads it back
// and holds the issue while an important finding is open. This file is the
// contract both roles share: the comment's marker and the record it hides.

import (
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// SpecReviewer is the role whose comment on an issue holds its spec's
// review; SpecKey keys that comment (`sticky=reviewer/spec`).
const (
	SpecReviewer = "reviewer"
	SpecKey      = "spec"
)

// SpecMarker marks the reviewer's comment on an issue's spec.
var SpecMarker = forge.Marker("sticky=" + SpecReviewer + "/" + SpecKey)

// SpecReview is what the reviewer's comment records of the spec it read.
type SpecReview struct {
	Body    string   // the digest of the body it read (BodyDigest); "" when no review was whole
	Round   int      // the reviews in a row that found an important finding open, this one included
	Open    int      // the important findings open, as it read the body
	In      []string // the sections their causes lie in, by heading
	Stopped bool     // the rounds spent: put to a person, not read again
	// Over is the digest of the body whose review could not be asked, the
	// reviewer's prompt for it over its context budget (#2296): not asked
	// again on that body. "" when the last try was not over budget.
	Over string
}

// SpecTop names, in the record, the text above an issue's sections: a
// name no heading holds, a heading read trimmed (worktext.Heading), so a
// section headed `## Description` is never taken for it (#3031). Escaped,
// the record writes it `+top`.
const SpecTop = " top"

// The record names a section by its heading in the body, as the issue's
// state does, read by meaning (ADR-0039). Each heading is escaped as a
// URL's query escapes a value: words, spaces, a comma or a "-->" read back
// whole, and a heading of letters only is written as it always was, so a
// record written before reads the same.
var specRecord = regexp.MustCompile(`<!-- workline:spec-review body=([0-9a-f]*) round=(\d+) open=(\d+) in=([A-Za-z0-9%+._~,-]*)( over=[0-9a-f]+)?( stopped)? -->`)

// String is the record as the comment hides it.
func (r SpecReview) String() string {
	stopped := ""
	if r.Stopped {
		stopped = " stopped"
	}
	in := make([]string, len(r.In))
	for i, h := range r.In {
		in[i] = url.QueryEscape(h)
	}
	over := ""
	if r.Over != "" {
		over = " over=" + r.Over
	}
	return fmt.Sprintf("<!-- workline:spec-review body=%s round=%d open=%d in=%s%s%s -->", r.Body, r.Round, r.Open, strings.Join(in, ","), over, stopped)
}

// ReadSpecReview reads the reviewer's record from an issue's comments: nil
// when it has none. The last comment carrying the marker is read (GitLab:
// one another token wrote is left behind). One that does not read is an
// error (#302), never taken for none: read as none, the spec was read
// again at round 1, night after night, in silence.
func ReadSpecReview(comments []string) (*SpecReview, error) {
	for i := len(comments) - 1; i >= 0; i-- {
		if !strings.Contains(comments[i], SpecMarker) {
			continue
		}
		m := specRecord.FindStringSubmatch(comments[i])
		if m == nil {
			return nil, UnreadRecord(comments[i], specOpening)
		}
		r := &SpecReview{Body: m[1], Over: strings.TrimPrefix(m[5], " over="), Stopped: m[6] != ""}
		r.Round, _ = strconv.Atoi(m[2])
		r.Open, _ = strconv.Atoi(m[3])
		for _, h := range strings.Split(m[4], ",") {
			name, err := url.QueryUnescape(h)
			if err != nil {
				return nil, UnreadRecord(comments[i], specOpening)
			}
			if name != "" {
				r.In = append(r.In, name)
			}
		}
		return r, nil
	}
	return nil, nil
}

// specOpening opens the reviewer's record in its comment on a spec.
const specOpening = "<!-- workline:spec-review"

// UnreadRecord says why a record the engine hid in a text does not read
// (#302): the line holding its opening, quoted as code so a summary shows
// it, or that the text holds none.
func UnreadRecord(text, opening string) error {
	for _, l := range strings.Split(text, "\n") {
		if i := strings.Index(l, opening); i >= 0 {
			line := []rune(strings.ReplaceAll(strings.TrimSpace(l[i:]), "`", "'"))
			if len(line) > 120 {
				line = append(line[:119], '…')
			}
			return fmt.Errorf("`%s` does not read", string(line))
		}
	}
	return fmt.Errorf("no `%s` line in it", strings.TrimPrefix(opening, "<!-- "))
}

// SpecRecordUnread is the rule said of an issue whose reviewer's record
// does not read (#302).
const SpecRecordUnread = "spec-record-unread"

// SpecUnread is what is said of an issue whose reviewer's record does not
// read: the record, why, and what becomes of the issue — held for a
// person, never read again in silence, which loops an agent call a night.
func SpecUnread(err error) string {
	return "the record hidden in the reviewer's comment on its spec does not read (" + err.Error() + "): not read again, and held from ready, " +
		"until a person deletes that comment — the spec then read anew, at round 1 — or accepts the issue (" + LabelAccepted + ")"
}

// SpecHold says why an issue's spec holds it from ready, "" when nothing
// does: rule and why, as a dropped act says them. A person's label
// `workline:accepted` is their yes to the issue as it reads: it lifts the
// hold, whatever the reviewer found.
func SpecHold(is forge.Issue, comments []string) (rule, why string) {
	if Accepted(is) {
		return "", ""
	}
	r, err := ReadSpecReview(comments)
	switch {
	case err != nil:
		return SpecRecordUnread, SpecUnread(err)
	case r == nil:
		return "spec-not-reviewed", "the reviewer has not read its spec yet: ready once it has and no important finding is open, or a person accepts it (" + LabelAccepted + ")"
	case r.Stopped && r.Open > 0 && r.Testers():
		// Its rounds spent on findings in the tester's Verification alone:
		// none a person's, the tester answers them as it writes its tests.
		return "", ""
	case r.Stopped:
		return "spec-rounds-spent", fmt.Sprintf("the reviewer's findings still open after %d rounds: a person's to decide, as the reviewer's comment on it asks (%s, or %s by hand)", r.Round, LabelAccepted, LabelReady)
	case r.Over != "" && r.Over == BodyDigest(is.Body) && r.Body != r.Over:
		return SpecOverBudget, SpecOverBudgetWhy
	case r.Body != BodyDigest(is.Body):
		return "spec-not-reviewed", "its spec changed since the reviewer read it: ready once it reads it again and no important finding is open"
	case r.Open > 0 && r.Testers():
		// Its findings lie in the tester's Verification alone (ADR-0066):
		// the tester answers them as it writes its tests, in needs-tests.
		return "", ""
	case r.Open > 0:
		return "spec-findings-open", fmt.Sprintf("%s of the reviewer open on its spec (round %d, in %s): the product owner answers at its next refine", Plural(r.Open, "important finding"), r.Round, r.Where())
	}
	return "", ""
}

// SpecOverBudget is the rule said of an issue whose spec review could not
// be asked on its body, the reviewer's prompt for it over the reviewer's
// context budget (#2296): not asked again on the same body, so the line
// does not wake it again and again with no agent call.
const SpecOverBudget = "spec-over-budget"

// SpecOverBudgetWhy is what is said of such an issue: why it waits, and
// what unblocks it.
var SpecOverBudgetWhy = "its spec review could not be asked, over budget: the reviewer's prompt for it is over the reviewer's context budget, and it is not asked again on the same text; " +
	"ready waits until a smaller issue (fewer or shorter files in its " + worktext.Name(worktext.Scope) + "), a split into several issues, or a larger budget for the reviewer, " +
	"then an edit of the issue or the reviewer's comment on it deleted, or a person accepts it (" + LabelAccepted + ")"

// SpecCleared says whether the reviewer read the issue's body as it is and
// found no important finding open but in the tester's Verification
// (ADR-0066), as SpecHold lets it through: the tester answers those. A
// record stopped on such findings alone clears it too.
func SpecCleared(is forge.Issue, comments []string) (*SpecReview, bool) {
	r, _ := ReadSpecReview(comments) // one that does not read clears nothing (SpecHold says it)
	if r == nil {
		return nil, false
	}
	if r.Open > 0 && r.Testers() {
		return r, r.Stopped || r.Body == BodyDigest(is.Body)
	}
	return r, !r.Stopped && r.Open == 0 && r.Body == BodyDigest(is.Body)
}

// SpecOpen is the reviewer's record when it holds important findings open
// on the body as it is, for the product owner to answer; nil otherwise.
func SpecOpen(is forge.Issue, comments []string) *SpecReview {
	r, _ := ReadSpecReview(comments) // one that does not read holds nothing to answer
	if r == nil || r.Stopped || r.Open == 0 || r.Body != BodyDigest(is.Body) || r.Testers() {
		return nil
	}
	return r
}

// Testers says whether the sections a review's findings lie in are all
// the tester's, the Verification (ADR-0066): none the product owner
// answers, nor a person.
func (r SpecReview) Testers() bool {
	return len(r.In) > 0 && !slices.ContainsFunc(r.In, func(h string) bool { return !worktext.Testers(worktext.MeaningOf(h)) })
}

// SpecForTester is the reviewer's last comment on an issue's spec when it
// holds important findings open in the tester's sections, the
// Verification (ADR-0066), and those sections by heading; "" otherwise.
// The body may have moved since, its drafts' marks gone at ready: the
// tester reads the findings against the issue as it is.
func SpecForTester(comments []string) (string, []string) {
	r, _ := ReadSpecReview(comments)
	if r == nil || r.Open == 0 { // its rounds spent too: the tester answers them
		return "", nil
	}
	var in []string
	for _, h := range r.In {
		if worktext.Testers(worktext.MeaningOf(h)) {
			in = append(in, h)
		}
	}
	if len(in) == 0 {
		return "", nil
	}
	for i := len(comments) - 1; i >= 0; i-- {
		if strings.Contains(comments[i], SpecMarker) {
			return comments[i], in
		}
	}
	return "", nil
}

// Where names the places a review's findings lie in, as a sentence says
// them: a section by its heading, the text above the sections as such;
// none named, a record written when a finding there was named nowhere.
func (r SpecReview) Where() string {
	if len(r.In) == 0 {
		return "no section its record names"
	}
	names := make([]string, len(r.In))
	for i, h := range r.In {
		names[i] = h
		if h == SpecTop {
			names[i] = "its text on top"
		}
	}
	return strings.Join(names, ", ")
}

// SectionAt is the section of a body a line lies in, by its `## ` (or
// `### `) heading above it; SpecTop above the first, where the
// body holds a text there (DescriptionOf); "" in the body's footer, or
// for no line.
func SectionAt(body string, line int) string {
	name := ""
	if main, _ := worktext.Footer(body); line < 1 || line > strings.Count(main, "\n")+1 {
		return ""
	}
	if DescriptionOf(body) != "" {
		name = SpecTop
	}
	for i, l := range strings.Split(body, "\n") {
		if i+1 > line {
			break
		}
		if h, ok := worktext.Heading(l); ok {
			name = h
		}
	}
	return name
}

// SectionDigest is the digest of a section's text, as the role wrote it:
// another text there is a person's.
func SectionDigest(body, name string) string {
	if name == DescriptionName {
		return DescriptionDigest(body)
	}
	return BodyDigest(worktext.ByMeaning(body)[worktext.MeaningOf(name)].Text)
}

// Rewritable is the one rule of whose a section of meaning m is
// (ADR-0060): the builder's part — the Scope — is the role's at every
// level, even a text a person wrote; the Verification is the tester's,
// never the product owner's (ADR-0066); the person's part — Need,
// Validation, an example, a bug's steps — only while it is still the
// role's own: a draft no person accepted — the role's, or one its writer
// marked `Draft:` (MarkedDraft, #1019) —, or a text as the role wrote it
// (the state's `wrote`). A person's text there is theirs: never
// rewritten, asked of them.
func Rewritable(is forge.Issue, st *State, m worktext.Meaning) bool {
	if worktext.Testers(m) {
		return false
	}
	return Builder(m) || (IsDraft(is.Body, m, st) || MarkedDraft(is.Body, m)) && !Accepted(is) || mine(st, m, worktext.ByMeaning(is.Body)[m].Text)
}

// mine says whether text is as the role wrote a section of meaning m (the
// state's `wrote`).
func mine(st *State, m worktext.Meaning, text string) bool {
	_, wrote := st.wrote(m)
	return wrote != "" && wrote == BodyDigest(text)
}

// The tester writes an issue's Verification from its acceptance tests, as
// a human tester writes the test plan (ADR-0066): which test proves which
// scenario. The product owner writes none.

// TesterMarker opens the Verification the tester wrote: a reader does
// not see it; the tester rewrites its own, never another's.
var TesterMarker = forge.Marker("verification=tester")

// TestersToWrite says whether the tester writes an issue's Verification
// in place of the one there: none, its own, or one the product owner
// wrote before ADR-0066, as it wrote it (its state po's `wrote`). A
// person's, or one a person edited, is kept.
func TestersToWrite(body string, po *State) bool {
	t := worktext.ByMeaning(body)[worktext.Verification].Text
	return strings.TrimSpace(t) == "" || strings.Contains(t, TesterMarker) || mine(po, worktext.Verification, t)
}

// Revisable are the sections of a body the role may rewrite to answer the
// reviewer's findings (#128): those the findings lie in that are
// Rewritable — the Scope always, the person's part while still the
// role's own (ADR-0060); never the tester's Verification (ADR-0066).
// A finding on the text on top, the role's (RolesTop), is answered by
// the Need that text is taken into (ADR-0039, amended): the Need, while
// it is missing or the role's own.
func Revisable(is forge.Issue, st *State, r *SpecReview) []string {
	if r == nil {
		return nil
	}
	have := worktext.ByMeaning(is.Body)
	var out []string
	for _, name := range r.In {
		if name == SpecTop {
			if need := have[worktext.Need]; TopRevisable(is, st) && !worktext.Has(out, worktext.Need) {
				out = append(out, cmp.Or(need.Heading, worktext.Name(worktext.Need)))
			}
			continue
		}
		m := worktext.MeaningOf(name)
		if _, ok := have[m]; ok && (slices.Contains(worktext.Required, m) || worktext.Testers(m)) && !worktext.Has(out, m) && Rewritable(is, st, m) {
			out = append(out, name)
		}
	}
	return out
}

// TopRevisable says whether the role may answer a finding on an issue's
// text on top: the role's (RolesTop), taken into a Need missing or still
// the role's own to rewrite.
func TopRevisable(is forge.Issue, st *State) bool {
	roles, _ := RolesTop(is, st)
	need := worktext.ByMeaning(is.Body)[worktext.Need]
	return roles && (strings.TrimSpace(need.Text) == "" || Rewritable(is, st, worktext.Need))
}

// Unrevised are the sections the role may rewrite now to answer the
// review open on the body as it is, that it was not given to rewrite when
// it answered that review (the state's `revised`): a review answered
// under the rule before ADR-0060 — the role asked a person for their
// Verification — read again once, the section rewritten this time.
func Unrevised(is forge.Issue, st *State, comments []string) []string {
	r := SpecOpen(is, comments)
	if r == nil || st == nil || r.Body != st.Answered {
		return nil // not answered yet: read for that, not for this
	}
	return slices.DeleteFunc(Revisable(is, st, r), func(n string) bool { return worktext.Has(st.Revised, worktext.MeaningOf(n)) })
}
