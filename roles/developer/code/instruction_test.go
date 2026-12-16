package developer

import (
	"os"
	"strings"
	"testing"
)

// A frozen test asked what the issue's Scope rules out, and the
// developer built it silently, no objection said (#2945). Its
// instruction says the issue wins, in any of its sections, that such a
// test gets an objection of kind `contradicts`, and that a frozen test
// left red never goes without one, while a red test that fits is the
// developer's to make pass. Only where a test asks what the
// issue rules out: a test that fits gets none. Whether the agent
// follows it is for the held-out measure, not for this test.
func TestInstructionIssueWinsOverAFrozenTest(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"Where a frozen test asks what the issue rules out, in any of its sections, the issue wins",
		"build what it says and object to the test, of kind `contradicts`",
		"Never leave a frozen test red without its objection",
		"a test that fits and is red is yours to make pass",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the developer's instruction does not say %q", want)
		}
	}
}

// A frozen test that checks half of its scenario, or runs on a fake
// alone, went green on a change that broke the other half: the
// developer added no test of its own (#2941). Its instruction tells it
// the frozen test is a floor, and to test the rest where it would
// still pass with the scenario broken; whether it does is the held-out
// measure's.
func TestInstructionFrozenTestIsAFloor(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"A frozen test is a floor",
		"would still pass with its scenario broken",
		"a half unchecked, a fake in place of the real code",
		"add your own test for the rest",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the developer's instruction does not say %q", want)
		}
	}
}

// The product owner's prompt said the developer builds from the body,
// never from the comments; the developer's, that a person's comment wins
// over the body (#3028). Both say one rule now: the product owner writes
// what a comment settles into the body, and until it is there the
// comment wins. The product owner's side is its own test
// (TestInstructionCommentWinsUntilInTheBody there).
func TestInstructionCommentWinsUntilInTheBody(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"What it settles, the product owner writes into the body; until it is there,",
		"the comment wins, and between two such comments the newer one",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the developer's instruction does not say %q", want)
		}
	}
}
