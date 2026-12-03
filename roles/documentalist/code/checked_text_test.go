package documentalist

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/verdict"
)

// Given a merge request run without an agent, with a doc suspect,
// When the documentalist writes its checklist of the docs to check,
// Then it tells the reader to move `checked` to a commit of the
// default branch, and no longer to "the commit it was read against",
// which an agent reads as its own commit.
func TestChecklistSaysACommitOfTheDefaultBranch(t *testing.T) {
	t.Setenv("WORKLINE_AI", "none")
	t.Setenv("WORKLINE_AI_WAITS", "")
	t.Setenv("WORKLINE_TARGET", "merge-request:7")
	in, ok := checklist([]verdict.Finding{{
		Rule:    "suspect",
		Where:   "docs/tech/auth.md",
		Level:   "block",
		Message: "the code it describes changed since it was checked:\nabc1234 feat: keep users signed in",
	}})
	if !ok {
		t.Fatal("no checklist written for a suspect doc")
	}
	v, _ := in.Value.(map[string]any)
	body, _ := v["body"].(string)
	if !strings.Contains(body, "a commit of the default branch") {
		t.Errorf("the checklist does not say a commit of the default branch:\n%s", body)
	}
	if strings.Contains(body, "to the commit it was read against") {
		t.Errorf("the checklist still says \"to the commit it was read against\":\n%s", body)
	}
}
