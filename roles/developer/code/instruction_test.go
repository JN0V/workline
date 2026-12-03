package developer

import (
	"os"
	"testing"
	"strings"
)

// Given the developer's instruction, When an agent reads what a doc's
// `checked` must name, Then the instruction says it names a commit of
// the default branch, never one of the agent's own branch.
func TestInstructionNamesTheCommitChecked(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	if want := "`checked` names a commit of the default branch"; !strings.Contains(string(data), want) {
		t.Errorf("the instruction does not hold %q", want)
	}
}
