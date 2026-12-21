package states

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// The line's word stays on one line.
// Given an issue lacking its Scope, whose product owner's state holds a
// note on several lines, When the line says what it waits on, Then the
// message is on one line, the note's words kept in order.
func TestUnrefinedWaitsFoldsANoteOnSeveralLines(t *testing.T) {
	is := forge.Issue{ID: 10, Title: "Rows lost", Author: "ann", Insider: true, Labels: []string{"workline:to-refine"},
		Body: "## Need\n\nA user exporting rows loses the last one.\n\n" + validationSection}
	state := "```yaml\nsources: []\nconfirmed: d8c4dff\nbody: " + record.BodyDigest(is.Body) +
		"\nsilent: |-\n  it lacks Scope; its note: two parts:\n\n    - the export;\n    - the report.\n```\n\n" + record.StateMarker(record.Keeper)
	got := unrefinedWaits(is, []forge.Note{{Body: state}})
	if strings.Contains(got, "\n") || !strings.HasSuffix(got, "its note: two parts: - the export; - the report.") {
		t.Errorf("unrefinedWaits = %q, want one line ending %q", got, "its note: two parts: - the export; - the report.")
	}
}
