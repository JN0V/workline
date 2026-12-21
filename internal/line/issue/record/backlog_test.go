package record

import "testing"

// The product owner's comment on an issue, with and without a note
// beside a waiting proposal.
func TestSayNoteBesideAProposal(t *testing.T) {
	proposed := []Pending{{Act: "kind", Line: "Label #7 `enhancement`, a feature.", Since: "2026-12-21"}}
	const note = "the run wrote no draft nor question for it; its note: #7 is two pieces of work: split it in two."
	const proposal = "- **Proposes**: Label #7 `enhancement`, a feature.\n\n" +
		"**Your answer:**\n\n- label `workline:accepted`: yes, done at its next run\n- comment: it revises what it proposes\n" +
		"- take `workline:proposed` off: not now\n- close the issue: it should not exist"
	const said = "**The product owner** read this issue and did not refine it.\n\n" +
		"- **Why**: " + note + "\n" +
		"- **Next**: it waits on its reporter: edit it, or answer in a comment, and the product owner reads it again."
	for _, c := range []struct {
		name string
		st   State
		want string
	}{
		{"a note beside a proposal shows both", State{Proposed: proposed, Label: "workline:proposed", Silent: note}, proposal + "\n\n" + said},
		{"a note alone reads as before", State{Silent: note}, said},
		{"a proposal with no note reads as before", State{Proposed: proposed, Label: "workline:proposed"}, proposal},
	} {
		if got := c.st.Say(); got != c.want {
			t.Errorf("%s:\n%q\nwant\n%q", c.name, got, c.want)
		}
	}
}
