package acts

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// A note on lines of its own stays in its bullet.
// Given the agent's note on an issue, written on several lines with a
// list, When the role says on the issue why it waits, Then each line of
// the note after the first is indented under the Why bullet, blank lines
// left empty, and the Next bullet follows it.
func TestSilentNoteLinesStayInTheWhyBullet(t *testing.T) {
	note := "#9 is two runs' work. Two parts:\n\n- the export writes every row;\n# the report counts them."
	said := record.Said("The product owner", "read this issue and did not refine it", silentWhy(nil, nil, note), "it waits on its reporter")
	want := "- **Why**: the run wrote no draft nor question for it; its note: #9 is two runs' work. Two parts:\n\n" +
		"  - the export writes every row;\n  # the report counts them.\n- **Next**: it waits on its reporter.\n"
	if !strings.Contains(said, want) {
		t.Errorf("the note's lines left the Why bullet:\n%s\nwant it to hold:\n%s", said, want)
	}
}

// A one-line note is said as written.
// Given a note on one line, When the role says why the issue waits, Then
// the note follows "its note:" unchanged.
func TestSilentNoteOnOneLineUnchanged(t *testing.T) {
	if got := silentWhy([]string{"Scope"}, nil, "no code was given for #7."); got !=
		"its body holds no text under a heading named Scope, and the run wrote no draft nor question for it; its note: no code was given for #7." {
		t.Errorf("silentWhy = %q", got)
	}
}
