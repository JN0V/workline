package productowner

import (
	"os"
	"strings"
	"testing"
)

// instruction is the role's prompt, its spaces folded.
func instruction(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

// A person's prose Validation goes to its tests, the tester naming its
// scenarios; the prompt still told the agent to correct a Validation
// "with no scenario a test can name" (#3028). It says the tester names
// them, and to propose no rewrite only to name them.
func TestInstructionProseValidationLeftToTheTester(t *testing.T) {
	text := instruction(t)
	for _, want := range []string{
		"a person's Validation nothing in it a test can check",
		"A person's Validation in prose stays as they wrote it: the tester names its scenarios from their words; propose no rewrite of it only to name them.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the product owner's instruction does not say %q", want)
		}
	}
	if strings.Contains(text, "no scenario a test can name") {
		t.Error("the product owner's instruction still corrects a Validation for naming no scenario")
	}
}
