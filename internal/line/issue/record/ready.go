package record

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// Hold gives each open issue carrying the label the parked label, on the
// copy returned, so that the board leaves it out of what is built next
// (`untestable-label`); the issues as they are when label is "".
func Hold(open []forge.Issue, label string) []forge.Issue {
	if label == "" {
		return open
	}
	out := slices.Clone(open)
	for i, is := range out {
		if slices.Contains(is.Labels, label) && !Parked(is) {
			out[i].Labels = append(slices.Clone(is.Labels), LabelParked)
		}
	}
	return out
}

// Parked says whether a person set an open issue aside.
func Parked(is forge.Issue) bool { return slices.Contains(is.Labels, LabelParked) }

// Readied says whether an issue went past refining: ready, or waiting
// for its tests on the way there (ADR-0059).
func Readied(is forge.Issue) bool {
	return slices.Contains(is.Labels, LabelReady) || slices.Contains(is.Labels, LabelNeedsTests)
}

// Offered says whether an issue may be offered to whoever builds next:
// ready, not blocked (ADR-0059), waiting on no open issue, no parent
// (ADR-0028, ADR-0029).
func Offered(is forge.Issue, open map[int]bool) bool {
	return slices.Contains(is.Labels, LabelReady) && !slices.Contains(is.Labels, LabelBlocked) && !Parked(is) && len(Waiting(is, open)) == 0 && len(Parts(is)) == 0
}

// Accepted says whether a person accepted an issue's drafts, by its label
// — read on the issue, never taken from a proposal.
func Accepted(is forge.Issue) bool {
	return slices.ContainsFunc(AcceptedLabels, func(l string) bool { return slices.Contains(is.Labels, l) })
}

// NotReady says what keeps an issue's body from ready: a section missing or
// empty, Need or Validation still a draft no person accepted nor edited. A
// person's text on top, with no Need section, is its Need (NeedOnTop).
func NotReady(is forge.Issue, st *State, accepted bool) []string {
	return notReady(is, st, accepted, true)
}

// notReady is NotReady, its writer's `Draft:` sections left out when
// marked is false: what keeps the issue from ready besides its drafts.
func notReady(is forge.Issue, st *State, accepted, marked bool) []string {
	body := is.Body
	have := worktext.ByMeaning(body)
	var out []string
	for _, m := range worktext.Required {
		text := strings.TrimSpace(have[m].Text)
		switch {
		case m == worktext.Need && text == "" && NeedOnTop(is, st):
		case text == "":
			out = append(out, worktext.Name(m)+" is missing")
		case !accepted && IsDraft(body, m, st):
			out = append(out, have[m].Heading+" is still a draft: accept it ("+LabelAccepted+") or edit it")
		case marked && !Accepted(is) && MarkedDraft(body, m):
			// Its writer's own `Draft:` (#1019): never taken as written,
			// nor as an assumption; rewritten first, or a person's yes.
			out = append(out, have[m].Heading+" opens with `Draft:`: rewrite it, or accept it ("+LabelAccepted+")")
		}
	}
	return out
}

// Marked says whether an issue's Need or Validation opens with its
// writer's `Draft:`, no person's yes on it (MarkedDraft): drafts that
// wait on a person's yes or a rewrite, never taken as written by
// silence nor as an assumption.
func Marked(is forge.Issue) bool {
	return !Accepted(is) && (MarkedDraft(is.Body, worktext.Need) || MarkedDraft(is.Body, worktext.Validation))
}

// BodyDigest is what the state keeps of a body, to tell when a person
// changed it.
func BodyDigest(body string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(body)))
	return fmt.Sprintf("%x", sum[:6])
}
