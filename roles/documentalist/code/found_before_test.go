package documentalist

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// What a pull request's run found before a check failed is kept, none of
// it blocking: the failure alone blocks, so a project's enforcement lowering
// one of these never lifts a check that did not run.
func TestFoundBeforeKeepsWhatWasFoundNoneBlocking(t *testing.T) {
	got := foundBefore([]verdict.Finding{
		{Rule: "checked-not-ancestor", Where: "docs/a.md", Level: "block", Message: "not on main"},
		{Rule: "shallow-clone", Level: "block", Message: "this clone is shallow"},
		{Rule: "suspect", Where: "docs/b.md", Message: "changed"},
	})
	if len(got) != 3 {
		t.Fatalf("findings dropped: %+v", got)
	}
	for _, f := range got {
		if f.Blocks() {
			t.Errorf("%s blocks on its own: %+v", f.Rule, f)
		}
	}
	if !strings.HasSuffix(got[0].Message, informsSaid) {
		t.Errorf("a check that ran is not told it only informs: %q", got[0].Message)
	}
	if strings.Contains(got[1].Message, informsSaid) {
		t.Errorf("a check that did not run is told it only informs: %q", got[1].Message)
	}
	if got[2].Level != "warn" || got[2].Message != "changed" {
		t.Errorf("a finding reported at no level is not a warning, as said: %+v", got[2])
	}
}
