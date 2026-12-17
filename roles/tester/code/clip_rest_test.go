package tester

import (
	"strings"
	"testing"
)

// A cut points to the rest
// Given a judge's material past its share (a test file, the rename's
// diff),
// When the material is written,
// Then the cut names the git command that reads it whole and says the
// judge cannot; a text within its share is given whole.
func TestClipRestSaysHowToReadIt(t *testing.T) {
	for _, n := range []int{factsTestsMax, renameFileMax, renameDiffMax} {
		got := clipRest(strings.Repeat("x", n+1), n, "git show abc1234:t_test.go")
		if !strings.Contains(got, "(cut: `git show abc1234:t_test.go` reads it whole; you cannot read it here") {
			t.Errorf("cut at %d: %q", n, got[len(got)-200:])
		}
	}
	if got := clipRest("short", factsTestsMax, "git show x"); got != "short" {
		t.Errorf("a short text changed: %q", got)
	}
}
