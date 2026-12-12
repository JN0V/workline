package backlog

import (
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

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

// Own are the sections of a body the role rewrites to answer a person's
// comment on its proposal (ADR-0038): those with text it may rewrite
// (Rewritable).
func Own(is forge.Issue, st *record.State) []string {
	have := worktext.ByMeaning(is.Body)
	var out []string
	for _, m := range record.Layout() {
		if s, ok := have[m]; ok && strings.TrimSpace(s.Text) != "" && record.Rewritable(is, st, m) {
			out = append(out, s.Heading)
		}
	}
	return out
}
