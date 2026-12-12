package backlog

import (
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// The tester writes an issue's Verification from its acceptance tests, as
// a human tester writes the test plan (ADR-0066): which test proves which
// scenario. The product owner writes none.

// TesterMarker opens the Verification the tester wrote: a reader does
// not see it; the tester rewrites its own, never another's.
var TesterMarker = forge.Marker("verification=tester")

// TestersToWrite says whether the tester writes an issue's Verification
// in place of the one there: none, its own, or one the product owner
// wrote before ADR-0066, as it wrote it (its state po's `wrote`). A
// person's, or one a person edited, is kept.
func TestersToWrite(body string, po *State) bool {
	t := worktext.ByMeaning(body)[worktext.Verification].Text
	return strings.TrimSpace(t) == "" || strings.Contains(t, TesterMarker) || mine(po, worktext.Verification, t)
}
