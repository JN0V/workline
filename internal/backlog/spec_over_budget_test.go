package backlog

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A review that could not be asked on a body, the reviewer's prompt over
// its budget (#2296), records that body: read back, it holds the issue as
// over budget, said with what unblocks it, on that body alone; the body
// changed, the spec waits on a review again.
func TestSpecOverBudgetHeldOnItsBodyAlone(t *testing.T) {
	is := forge.Issue{Body: "## Need\n\nA.\n\n## Scope\n\na.go"}
	digest := record.BodyDigest(is.Body)
	r := record.SpecReview{Round: 1, Over: digest, Stopped: false}
	got, err := record.ReadSpecReview([]string{r.String() + "\n\n" + record.SpecMarker})
	if err != nil || got == nil || got.Over != digest || got.Body != "" || got.Round != 1 || got.Stopped {
		t.Fatalf("read back %+v (%v) from %q", got, err, r.String())
	}
	stopped := record.SpecReview{Body: "3f9a1c0e2b7d", Over: digest, Stopped: true, In: []string{"Scope"}}
	if got, err := record.ReadSpecReview([]string{stopped.String() + "\n\n" + record.SpecMarker}); err != nil || got == nil || got.Over != digest || !got.Stopped {
		t.Fatalf("read back %+v (%v) from %q", got, err, stopped.String())
	}
	comments := []string{r.String() + "\n\n" + record.SpecMarker}
	rule, why := record.SpecHold(is, comments)
	if rule != record.SpecOverBudget {
		t.Fatalf("held %q, want %q", rule, record.SpecOverBudget)
	}
	for _, s := range []string{"spec review", "over budget", "smaller issue", "split", "larger budget"} {
		if !strings.Contains(why, s) {
			t.Errorf("why %q does not say %q", why, s)
		}
	}
	if _, cleared := record.SpecCleared(is, comments); cleared {
		t.Error("an over-budget review cleared the spec")
	}
	edited := forge.Issue{Body: is.Body + "\n\nb.go"}
	if rule, _ := record.SpecHold(edited, comments); rule != "spec-not-reviewed" {
		t.Errorf("its body changed: held %q, want spec-not-reviewed", rule)
	}
	if rule, _ := record.SpecHold(forge.Issue{Body: is.Body, Labels: []string{record.LabelAccepted}}, comments); rule != "" {
		t.Errorf("accepted by a person: held %q", rule)
	}
	// A record with no over= written as before.
	old := "<!-- workline:spec-review body=d424ff914f28 round=1 open=2 in=Verification,Scope -->"
	if s := (record.SpecReview{Body: "d424ff914f28", Round: 1, Open: 2, In: []string{"Verification", "Scope"}}).String(); s != old {
		t.Fatalf("written %q, want %q", s, old)
	}
}
