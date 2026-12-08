package backlog

// A correction the role proposes on a section of the person's part
// (ADR-0078): where the repository settles what a person wrote wrong, or a
// person's Validation names no scenario the tester reads, the role gives
// the corrected text in a `refine`, naming it in `correct`. It is never
// written over theirs (section-kept): it is proposed on the issue, and a
// person's yes (workline:accepted) writes it.

import (
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/work"
)

// correctable are the meanings of the person's part a correction may be
// proposed on: the Scope is the role's own to rewrite, the Verification
// the tester's.
var correctable = []work.Meaning{work.Need, work.Example, work.Steps, work.Validation}

// corrections are the sections c names in Correct, by meaning or heading,
// that body holds with text and c gives another text for: what it
// proposes to correct, by heading.
func corrections(body string, c Proposal) []string {
	have := work.ByMeaning(body)
	var out []string
	for _, m := range correctable {
		if !slices.ContainsFunc(c.Correct, func(n string) bool {
			n = strings.TrimSpace(n)
			return work.Meaning(strings.ToLower(n)) == m || work.MeaningOf(n) == m
		}) {
			continue
		}
		old, ok := have[m]
		text := strings.TrimSpace(c.Text(m))
		if !ok || strings.TrimSpace(old.Text) == "" || text == "" || squeeze(StripDrafts(old.Text)) == squeeze(text) {
			continue
		}
		out = append(out, old.Heading)
	}
	return out
}

// splitCorrection splits a refine into what it writes now, facts, and the
// correction it proposes, corr: the sections c.Correct names, their text
// alone.
func splitCorrection(body string, c Proposal, role string) (facts, corr Proposal) {
	facts = c
	corr = Proposal{Do: "refine", Issue: c.Issue, Why: c.Why, Correct: slices.Clone(c.Correct), Added: slices.Clone(c.Correct)}
	for _, h := range c.Correct {
		m := work.MeaningOf(h)
		corr.setText(m, c.Text(m))
		facts.setText(m, "")
	}
	facts.Correct = nil
	_, facts.Added, _ = Refine(body, facts, role)
	return facts, corr
}

// setText sets the text c gives the section of meaning m.
func (c *Proposal) setText(m work.Meaning, text string) {
	switch m {
	case work.Need:
		c.Need = text
	case work.Example:
		c.Example = text
	case work.Steps:
		c.Steps = text
	case work.Validation:
		c.Validation = text
	}
}

// corrected says what accepting a correction does: the sections replaced,
// a person's text kept until then.
func corrected(c Proposal) string {
	return "Replace its " + and(c.Correct) + " with the corrected text below; what is there stays until a person says yes."
}
