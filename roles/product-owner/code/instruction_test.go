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

// The product owner's prompt said the tester and the developer build
// from the body, never from the comments; the developer's, that a
// person's comment wins over the body (#3028). One rule now, in both:
// the product owner writes what the comment settles into the body, and
// until it is there the developer takes the comment over it. The
// developer's side is its own test. Whether the agent follows it is for
// the held-out measure.
func TestInstructionCommentWinsUntilInTheBody(t *testing.T) {
	text := instruction(t)
	for _, want := range []string{
		"you write into the Scope with a `refine`, its whole new text",
		"The tester reads the body alone; until it is there, the developer takes the comment over the body, and between two such comments the newer one",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the product owner's instruction does not say %q", want)
		}
	}
	if strings.Contains(text, "never from the comments") {
		t.Error("the product owner's instruction still says the developer builds never from the comments")
	}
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
