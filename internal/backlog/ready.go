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

// ReadyRemoves are the labels an issue moved to ready loses: those of its
// way there, and a person's yes, in either spelling, with the role's
// proposal label (ADR-0038).
func ReadyRemoves(is forge.Issue) []string {
	out := []string{LabelToRefine, LabelDraft, LabelAccepted}
	for _, l := range []string{ScopedAccepted, LabelProposed, ScopedProposed} {
		if slices.Contains(is.Labels, l) {
			out = append(out, l)
		}
	}
	return out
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

// Agreement is who agreed, in a reply, to the text last proposed to an
// issue's reporter (ADR-0021): after the last round, that round a
// proposal, the last comment of the reporter or of a person of the
// project — never a bot's, nor someone's the forge does not name — has
// AgreeWord as its first line. "" when there is none.
func Agreement(notes []forge.Note, is forge.Issue, role string) string {
	last := -1
	for i, n := range notes {
		if Round(n.Body, role) {
			last = i
		}
	}
	if last < 0 {
		return ""
	}
	if m, _ := EngineMarker(notes[last].Body); !strings.Contains(m, "/proposal=") {
		return "" // the last round asked: a question is not agreed to
	}
	// The last word of those who may agree: a stranger's "+1" or a bot's
	// note after it neither gives nor takes back an agreement; a later
	// word of the reporter's or the project's does.
	var reply *forge.Note
	for i := last + 1; i < len(notes); i++ {
		n := &notes[i]
		if _, engine := EngineMarker(n.Body); engine || n.Bot || n.Author == "" || (n.Author != is.Author && !n.Insider) {
			continue
		}
		reply = n
	}
	if reply == nil {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(reply.Body), "\n")
	first = strings.ToLower(strings.TrimSpace(first))
	if first != AgreeWord && first != AgreeWord+"." && first != AgreeWord+"!" {
		return ""
	}
	return reply.Author
}

// checkAgreed checks a refine written on a reply's agreement against the
// forge itself: the agreement there, by the same person, and the sections
// those last proposed. Anything else is not written.
func (p *Plan) checkAgreed(f forge.Backlog, role string, c *Proposal) (rule, why string) {
	if c.Agreed == "" {
		return "", ""
	}
	if c.Do != "refine" {
		c.Agreed = ""
		return "", ""
	}
	is, ok := p.issues[c.Issue]
	if !ok {
		return "no-state", fmt.Sprintf("#%d is not an open issue", c.Issue)
	}
	notes, err := f.Notes(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return "no-state", err.Error()
	}
	last := LastProposal(forge.Bodies(notes), role)
	if who := Agreement(notes, is, role); who == "" || who != c.Agreed || last == nil ||
		last.Need != c.Need || last.Example != c.Example || last.Steps != c.Steps ||
		last.Verification != c.Verification || last.Validation != c.Validation || last.Scope != c.Scope {
		return "not-agreed", "no reply agreeing to the text last proposed to its reporter: nothing of it is written in the body"
	}
	return "", ""
}
