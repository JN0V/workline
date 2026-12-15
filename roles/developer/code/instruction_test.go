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
