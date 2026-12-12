package backlog

import (
	"github.com/JN0V/workline/internal/base/worktext"
)

// setText sets the text c gives the section of meaning m.
func (c *Proposal) SetText(m worktext.Meaning, text string) {
	switch m {
	case worktext.Need:
		c.Need = text
	case worktext.Example:
		c.Example = text
	case worktext.Steps:
		c.Steps = text
	case worktext.Validation:
		c.Validation = text
	}
}

// corrected says what accepting a correction does: the sections replaced,
// a person's text kept until then.
func corrected(c Proposal) string {
	return "Replace its " + And(c.Correct) + " with the corrected text below; what is there stays until a person says yes."
}
