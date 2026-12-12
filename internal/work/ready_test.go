package work

import (
	"testing"

	"github.com/JN0V/workline/internal/base/worktext"
)

// Ready reads the required sections through the table: under a new name,
// an old one, or both, an item is ready alike; a missing one is named as
// the table writes it.
func TestReadyFollowsTheTable(t *testing.T) {
	defer func(was worktext.Table) { worktext.Headings = was }(worktext.Headings)
	worktext.Headings = worktext.Headings.With(worktext.Validation, "Accepted when")
	for _, v := range []string{"## Accepted when\n\nB.", "## Validation\n\nB.", "## Accepted when\n\n_No response_\n\n## Validation\n\nB."} {
		if missing := check("## Need\n\nA.\n\n" + v + "\n\n## Verification\n\nC.\n\n## Scope\n\nD."); len(missing) > 0 {
			t.Errorf("%q: %v", v, missing)
		}
	}
	missing := check("## Need\n\nA.\n\n## Verification\n\nC.\n\n## Scope\n\nD.")
	if len(missing) != 1 || missing[0].Where != "Accepted when" || missing[0].Message != "## Accepted when is missing or empty" {
		t.Errorf("missing = %+v", missing)
	}
}
