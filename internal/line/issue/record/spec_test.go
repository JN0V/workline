package record

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A spec the reviewer has not read, or read before it changed, is held
// until it reads it with no important finding open, or a person
// accepts it: the hold says so, and promises no ready the line does
// not give (#3184).
func TestSpecHoldPromisesNoReady(t *testing.T) {
	is := forge.Issue{Body: "## Need\n\nA.\n\n## Validation\n\nC.\n\n---\n\n## Scope\n\nD."}
	changed := []string{"<!-- workline:spec-review body=" + BodyDigest("## Need\n\nB.") + " round=1 open=0 in= -->\n\n" + SpecMarker}
	for name, comments := range map[string][]string{"not read": nil, "changed": changed} {
		rule, why := SpecHold(is, comments)
		if rule != "spec-not-reviewed" {
			t.Fatalf("%s: rule %q", name, rule)
		}
		if strings.Contains(why, "ready once") || !strings.Contains(why, "held until") || !strings.Contains(why, LabelAccepted) {
			t.Errorf("%s: the hold promises a ready or names no person's way: %q", name, why)
		}
	}
}
