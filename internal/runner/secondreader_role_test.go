package runner

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// The second reader reads with its own prompt and ends on the role's
// rules, never on the rules of the kind of task it follows.
func TestSecondReaderRole(t *testing.T) {
	r := &role.Role{Name: "tester", Intentions: []string{"patch", "note"}}
	r.InstructionFacet, r.PolicyFacet = "tasks/write.md", "tasks/write-policy.md"
	r.TaskIntentions = []string{"patch"}
	r.Context.Skills = []string{"go"}

	got := secondReaderRole(r)
	if got.InstructionFacet != secondReaderFacet {
		t.Errorf("instruction %q, want %q", got.InstructionFacet, secondReaderFacet)
	}
	if got.PolicyFacet != "" {
		t.Errorf("policy %q, want the role's own (\"\")", got.PolicyFacet)
	}
	if !slices.Equal(got.Intentions, []string{"note"}) || got.TaskIntentions != nil || got.Context.Skills != nil {
		t.Errorf("answers %v, task %v, skills %v: want a note only, no task's, no skill", got.Intentions, got.TaskIntentions, got.Context.Skills)
	}
	if r.PolicyFacet != "tasks/write-policy.md" || r.InstructionFacet != "tasks/write.md" {
		t.Errorf("the tester's role changed: %q, %q", r.InstructionFacet, r.PolicyFacet)
	}
}
