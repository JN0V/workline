package backlog

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/worktext"
)

// The tester's Verification line for a scenario with no new test, in its
// words: a person judges it, or the test already there that it names
// proves it.
func TestScenarioProofReadsNoNewTest(t *testing.T) {
	validation := "- **Empty day:** Given a day with no sale, When I export it, Then an empty day writes a header only.\n"
	q := scenarioProof("an empty day writes a header only", validation, worktext.Section{Text: "- **Empty day:** no new test, the tester says: the report opens in a spreadsheet app.\n"})
	if !strings.Contains(q.short, "gives no new test for it (the report opens in a spreadsheet app): a person judges") {
		t.Errorf("short = %q", q.short)
	}
	q = scenarioProof("an empty day writes a header only", validation, worktext.Section{Text: "- **Empty day:** no new test, the tester says: the page names `header_only` in prose; the review reads it.\n"})
	if len(q.tests) != 0 || !strings.HasSuffix(q.short, ": a person judges") {
		t.Errorf("a word of the reason is read as a test: %+v", q)
	}
	q = scenarioProof("an empty day writes a header only", validation, worktext.Section{Text: "- **Empty day:** no new test, the tester says: kept as today: guarded by `tests.test_empty`.\n"})
	if q.short != "" || len(q.tests) != 1 || q.tests[0] != "tests.test_empty" {
		t.Errorf("a guard named is not its proof: %+v", q)
	}
}
