package tester

import (
	"os"
	"strings"
	"testing"
)

// A tester's test that commits in a temporary repository went through
// the machine's global git config: on a machine with workline's global
// hooks, its commit was refused before the test checked anything (#941).
// The tester's instruction tells it to isolate git, as the project's
// own tests do.
func TestInstructionIsolatesGit(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)`) {
		t.Error("the tester's instruction does not tell it to point git's global config at the null device")
	}
}

// An objection's kind is read by the agent, from its why, in the
// tester's own prompt: no word of the kind routes it (#2678). Even in
// part, a why questioning the scenario is the product owner's, and the
// note names the test's weakness too.
func TestInstructionReadsAnObjectionsKind(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"even in part", "opening `need:`", "the\n  test's weakness", "wholly about what the test checks"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the tester's instruction does not say %q", want)
		}
	}
}

// The tester tries to cheat its own test first with the same list: each
// clause of its scenario with the assertion that fails if it is wrong,
// written in the test's comment, a clause with none given its
// assertion (#3166).
func TestInstructionListsEachClauseWithItsAssertion(t *testing.T) {
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"try to cheat each test**: first list its scenario's clauses",
		"each part of its Given and of its Then",
		"to whom or which one, when)",
		"the assertion that fails if it is wrong",
		"Write the list in the test's comment",
		"A clause with none: add its assertion",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the tester's instruction does not say %q", want)
		}
	}
}
