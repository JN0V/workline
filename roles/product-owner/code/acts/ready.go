package acts

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// ReadyRemoves are the labels an issue moved to ready loses: those of its
// way there, and a person's yes, in either spelling, with the role's
// proposal label (ADR-0038).
func ReadyRemoves(is forge.Issue) []string {
	out := []string{record.LabelToRefine, record.LabelDraft, record.LabelAccepted}
	for _, l := range []string{record.ScopedAccepted, record.LabelProposed, record.ScopedProposed} {
		if slices.Contains(is.Labels, l) {
			out = append(out, l)
		}
	}
	return out
}

// Agreement is who agreed, in a reply, to the text last proposed to an
// issue's reporter (ADR-0021): after the last round, that round a
// proposal, the last comment of the reporter or of a person of the
// project — never a bot's, nor someone's the forge does not name — has
// AgreeWord as its first line. "" when there is none.
func Agreement(notes []forge.Note, is forge.Issue, role string) string {
	last := -1
	for i, n := range notes {
		if record.Round(n.Body, role) {
			last = i
		}
	}
	if last < 0 {
		return ""
	}
	if m, _ := record.EngineMarker(notes[last].Body); !strings.Contains(m, "/proposal=") {
		return "" // the last round asked: a question is not agreed to
	}
	// The last word of those who may agree: a stranger's "+1" or a bot's
	// note after it neither gives nor takes back an agreement; a later
	// word of the reporter's or the project's does.
	var reply *forge.Note
	for i := last + 1; i < len(notes); i++ {
		n := &notes[i]
		if _, engine := record.EngineMarker(n.Body); engine || n.Bot || n.Author == "" || (n.Author != is.Author && !n.Insider) {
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
func (p *Plan) checkAgreed(f forge.Backlog, role string, c *record.Proposal) (rule, why string) {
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

// LeftOpen says why a clean spec review does not move an issue to ready
// with no agent (#1395): the product owner left it open itself, and its
// own judgement stands over the reviewer's record. "" when it did not.
//   - Its question to a person waits: no comment after it, no assumption
//     taken for it (ADR-0060). An answer, or the assumption written past
//     the delay, lifts it.
//   - It moved the issue back to refine on the body as it is: a body
//     changed lifts it. A person's comment since is read by the agent
//     first (Unheard), whose own `ready` is taken; a person putting the
//     label back undoes the move.
func LeftOpen(st *record.State, notes []forge.Note, is forge.Issue, role string) string {
	if s, open := record.Unanswered(notes, role, is); open && (st == nil || st.Assumed < s.Round) {
		return "its question to a person waits for an answer, or for its assumption once the delay passed (acts.ask.wait)"
	}
	if st == nil {
		return ""
	}
	for i := len(st.Did) - 1; i >= 0; i-- {
		switch d := st.Did[i]; d.Act {
		case "ready":
			return ""
		case "unready":
			if d.Body != "" && d.Body == record.BodyDigest(is.Body) {
				return "the product owner moved it back to refine on " + d.Day + ", its body unchanged since"
			}
			return ""
		}
	}
	return ""
}
