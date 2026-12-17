package acts

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A spec over the reviewer's context budget is read in parts: no size
// holds it. A record written when such a review was not asked, its body
// marked `over=`, still reads; it holds the spec only as a review not yet
// had, asked again, never as a size.
func TestSpecOnceOverBudgetAskedAgain(t *testing.T) {
	is := forge.Issue{Body: "## Need\n\nA.\n\n## Scope\n\na.go"}
	digest := record.BodyDigest(is.Body)
	old := "<!-- workline:spec-review body= round=1 open=0 in= over=" + digest + " -->\n\n" + record.SpecMarker
	got, err := record.ReadSpecReview([]string{old})
	if err != nil || got == nil || got.Body != "" || got.Round != 1 || got.Stopped {
		t.Fatalf("read back %+v (%v) from %q", got, err, old)
	}
	if rule, _ := record.SpecHold(is, []string{old}); rule != "spec-not-reviewed" {
		t.Errorf("held %q, want spec-not-reviewed: its review is asked again", rule)
	}
	if _, cleared := record.SpecCleared(is, []string{old}); cleared {
		t.Error("a review never had cleared the spec")
	}
	// A record is written as before, with no over=.
	want := "<!-- workline:spec-review body=d424ff914f28 round=1 open=2 in=Verification,Scope -->"
	if s := (record.SpecReview{Body: "d424ff914f28", Round: 1, Open: 2, In: []string{"Verification", "Scope"}}).String(); s != want {
		t.Fatalf("written %q, want %q", s, want)
	}
}
