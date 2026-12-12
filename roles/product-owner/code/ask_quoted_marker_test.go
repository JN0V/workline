package productowner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/checks/testdef"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/codepick"
)

// A person's comment quoting a marker's name is a person's (#2669): what
// it names is asked of the picker. The same body by workline's own
// account is the engine's, left out.
func TestAskOfKeepsAPersonsCommentQuotingAMarker(t *testing.T) {
	t.Setenv("WORKLINE_APP_ID", "")
	quote := "The reader lives in reader_quoted_word. Drop the `<!-- workline:verdict -->` line."
	is := forge.Issue{ID: 2669, Title: "Quoted", Body: "## Need\n\nA need.\n"}
	wrote := forge.WroteOn(&forge.Fake{})
	for _, c := range []struct {
		by   string
		want bool
	}{{"dana", true}, {"workline-bot", false}} {
		notes := []forge.Note{{Body: quote, Author: c.by, Insider: true}}
		a := askOf(&codepick.Picker{}, testdef.Def{}, is, &record.State{}, notes, wrote, "", 0)
		if got := strings.Contains(a.Text, "reader_quoted_word"); got != c.want {
			t.Errorf("askOf with the comment by %s: asked of it = %v, want %v", c.by, got, c.want)
		}
	}
}
