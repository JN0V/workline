package backlog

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

// Accepted says whether a person accepted an issue's drafts, by its label
// — read on the issue, never taken from a proposal.
func Accepted(is forge.Issue) bool {
	return slices.ContainsFunc(AcceptedLabels, func(l string) bool { return slices.Contains(is.Labels, l) })
}

// NotReady says what keeps an issue's body from ready: a section missing or
// empty, Need or Validation still a draft no person accepted nor edited. A
// person's text on top, with no Need section, is its Need (NeedOnTop).
func NotReady(is forge.Issue, st *State, accepted bool) []string {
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
		case !Accepted(is) && MarkedDraft(body, m):
			// Its writer's own `Draft:` (#1019): never taken as written,
			// nor as an assumption; rewritten first, or a person's yes.
			out = append(out, have[m].Heading+" opens with `Draft:`: rewrite it, or accept it ("+LabelAccepted+")")
		}
	}
	return out
}

// BodyDigest is what the state keeps of a body, to tell when a person
// changed it.
func BodyDigest(body string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(body)))
	return fmt.Sprintf("%x", sum[:6])
}
