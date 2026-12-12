package backlog

import (
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// WithVerification is a body with text as its Verification, the tester's:
// added where it is missing or empty, its own or the product owner's
// (TestersToWrite) rewritten; a person's is kept word for word, and
// changed is false.
func WithVerification(body, text string, po *record.State) (out string, changed bool) {
	if !record.TestersToWrite(body, po) {
		return body, false
	}
	old := worktext.ByMeaning(body)[worktext.Verification]
	c := record.Proposal{Verification: record.TesterMarker + "\n\n" + strings.TrimSpace(text)}
	if strings.TrimSpace(old.Text) != "" {
		c.Revise = []string{old.Heading}
	}
	out, added, _ := Refine(body, c, TesterRole)
	return out, len(added) > 0
}
