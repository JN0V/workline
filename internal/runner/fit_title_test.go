package runner

import (
	"strings"
	"testing"
)

// A title replaced is said: Given a role proposing a title past what a
// squash leaves, When its merge request opens, Then the role's own title
// is used and the body says the one proposed, its length and the bound.
func TestFitTitleSaysTheTitleReplaced(t *testing.T) {
	long := "fix(tester): " + strings.Repeat("a", 80)
	title, body := fitTitle(long, "Closes #3", "tester", false)
	if title != DefaultTitle("tester") || !strings.HasPrefix(body, "Closes #3\n\nThe title proposed, \""+long+"\", runs 93 characters, past the 63") {
		t.Errorf("title %q, body %q", title, body)
	}
	if title, body := fitTitle("fix: short", "b", "tester", true); title != "fix: short" || body != "b" {
		t.Errorf("a title that fits: %q, %q", title, body)
	}
	if _, body := fitTitle(long, "", "tester", false); !strings.HasPrefix(body, "The title proposed, ") {
		t.Errorf("an empty body: %q", body)
	}
	if _, body := fitTitle("", "b", "tester", false); body != "b" {
		t.Errorf("no title: body %q", body)
	}
}
