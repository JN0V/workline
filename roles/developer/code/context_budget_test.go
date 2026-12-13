package developer

import (
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// No context budget (D35 of the developer's report, 2026-12-13): its
// agent reads the repository itself, so the task's size says nothing of
// what it reads. Given the shipped role, When it is loaded, Then it sets
// no context budget: a long issue or thread is never refused as
// prompt-over-budget before its agent is asked.
func TestRoleSetsNoContextBudget(t *testing.T) {
	r, err := role.Load("../..", "developer")
	if err != nil {
		t.Fatal(err)
	}
	if r.Context.Budget != 0 {
		t.Errorf("context.budget = %d, want none: the developer's agent reads the repository itself", r.Context.Budget)
	}
}
