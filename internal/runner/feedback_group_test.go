package runner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// A re-ask says a finding many places share once, their places listed:
// 132 tests green on the base, each its own line, made a re-ask of
// 113,919 characters (the tester's 12-11 held-out run).
func TestFeedbackGroupsOneMessage(t *testing.T) {
	const green = "passes on the base: it proves nothing the base does not already do"
	fb := feedback([]verdict.Finding{
		{Rule: "test-green-on-base", Where: "a.test_one", Message: green},
		{Rule: "tests-lint", Where: "t.sh", Message: "t.sh:4: errcheck"},
		{Rule: "test-green-on-base", Where: "a.test_two", Message: green},
		{Rule: "test-green-on-base", Where: "a.test_three", Message: "is skipped on the base"},
	})
	want := "- test-green-on-base, a.test_one, a.test_two: " + green + "\n" +
		"- tests-lint: t.sh:4: errcheck\n" +
		"- test-green-on-base, a.test_three: is skipped on the base\n"
	if fb != want {
		t.Errorf("feedback:\n%s\nwant:\n%s", fb, want)
	}
	if strings.Count(fb, green) != 1 {
		t.Error("one message said more than once")
	}
}
