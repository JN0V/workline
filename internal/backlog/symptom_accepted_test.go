package backlog

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Accepted by a person
// Given a bug's parent a person accepted, with no green proof, When the
// line runs, Then its tests are not merged unproven, and the parent says
// why: what is said to it names the tests and that they were not merged.
func TestAcceptedBugParentSaysItsTestsWereNotMerged(t *testing.T) {
	red := func(int) (record.Symptom, bool, error) {
		return record.Symptom{Issue: 3, Parts: []int{6, 7}, Why: "red on main"}, true, nil
	}
	p := &Plan{issues: map[int]forge.Issue{3: {ID: 3, Labels: []string{"bug"}, Children: []int{6, 7}}}, config: record.Config{Symptom: red}}
	c := record.Proposal{Do: "close", Issue: 3, Parent: true, Why: "its 2 parts are closed", Ticked: "ann"}
	p.bugParent(&c, nil)
	said := strings.ToLower(Comment(c, "product-owner") + "\n" + c.Why)
	for _, want := range []string{"merge", "test"} {
		if !strings.Contains(said, want) {
			t.Errorf("an accepted parent with no green proof is told %q, which lacks %q: its tests were not merged, and why", said, want)
		}
	}
}
