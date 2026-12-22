package record

import (
	"strings"
	"testing"
)

// A ready that takes drafts on a person's answer quotes it on one line:
// an answer over several lines keeps the sentence whole.
func TestReadyOnAnAnswerQuotesItOnOneLine(t *testing.T) {
	c := Proposal{Do: "ready", Issue: 9, Why: "answered", Assumed: []string{"Need", "Validation"}, Answered: "@ann",
		Quote: &Quote{Issue: 9, Text: "Remove it\nfrom the status page.\n\n  Nothing replaces it. "}}
	said := Describe(c, "Moved")
	if want := "on @ann's answer, “Remove it from the status page. Nothing replaces it.”, said under"; !strings.Contains(said, want) {
		t.Errorf("said %q, want it to hold %q", said, want)
	}
}
