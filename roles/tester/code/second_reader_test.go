package tester

import (
	"os"
	"strings"
	"testing"
)

// The second reader passed a test that asserted the event told, not to
// the listener the scenario names: a late subscriber told instead
// (#3166). Its prompt has it go through each test's scenario clause by
// clause, the Given's included, each with the assertion that fails if
// it is wrong; a clause with none is an objection naming it; its note
// opens on its verdict, `NO OBJECTION` as before, the list below.
// Whether the agent follows it is for the held-out measure.
func TestSecondReaderAsksAnAssertionPerClause(t *testing.T) {
	data, err := os.ReadFile("../prompts/second-reader.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"go through its scenario clause by clause",
		"each part of its Given and of its Then",
		"the assertion that fails if it is wrong",
		"A clause with none is an objection, naming the clause",
		"its first line your verdict",
		"`NO OBJECTION`, when every clause has its assertion",
		"Below it, either way, the list",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the second reader's prompt does not say %q", want)
		}
	}
}
