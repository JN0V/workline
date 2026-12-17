package auditor

import (
	"strings"
	"testing"
)

// Given a sample's results written on an earlier version, holding a read
// said `unearned` on its sources' size alone, When they are applied, Then
// that read is no false `checked` to put back, and the week's comment
// says so of it, never dropping it in silence.
func TestApplySaysAnOldUnearnedReadIsNotActedOn(t *testing.T) {
	r := Read{Doc: "docs/a.md", Verdict: "unearned", Why: "its sources do not fit whole"}
	got := docLines(r)
	if !strings.Contains(got, "**docs/a.md**") || !strings.Contains(got, "nothing is put back") {
		t.Fatalf("an old unearned read is said: %q", got)
	}
	res := &Result{Week: "2026-W50", Window: "the week", Vouched: 1, Reads: []Read{r}}
	if out := report(res, nil, nil, 0); !strings.Contains(out, "nothing is put back") || strings.Contains(out, "set back to step 0") {
		t.Fatalf("the week's comment on an old unearned read: %q", out)
	}
}
