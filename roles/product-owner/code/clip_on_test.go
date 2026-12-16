package productowner

import (
	"strings"
	"testing"
)

// A cut points to the rest
// Given an issue's text past what a task gives of it,
// When the task is written,
// Then the cut says the rest is on the issue's page on the forge, which
// the agent cannot read; a text within it is given whole.
func TestClipOnSaysWhereTheRestIs(t *testing.T) {
	for _, n := range []int{bodyMax / 2, bodyMax, bodyWholeMax} {
		got := clipOn(strings.Repeat("x", n+1), n, 42)
		if !strings.Contains(got, "the rest is on #42's page on the forge, which you cannot read here") {
			t.Errorf("cut at %d: %q", n, got[len(got)-200:])
		}
	}
	if got := clipOn(" short ", bodyMax, 42); got != "short" {
		t.Errorf("a short text changed: %q", got)
	}
}
