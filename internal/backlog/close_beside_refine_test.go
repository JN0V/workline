package backlog

import (
	"github.com/JN0V/workline/internal/line/issue/record"
	"strings"
	"testing"
)

// No close beside a narrowing (#2646): Given a close of an issue as done
// dropped beside a refine of it in the same run, When the refine is said on
// the issue, Then its line says the close was dropped and why, never an
// advice to close.
func TestRefineSaysTheCloseDropped(t *testing.T) {
	c := record.Proposal{Do: "refine", Issue: 9, Added: []string{"Scope"}, Revise: []string{"Scope"}, CloseDropped: true}
	line := refined(c)
	if !strings.Contains(line, "Not proposed: a close of it as done") || !strings.Contains(line, "refines it to what is left") {
		t.Errorf("the refine does not say the close dropped beside it:\n%s", line)
	}
	if strings.Contains(line, "Close it yourself") {
		t.Errorf("the refine's line advises a close:\n%s", line)
	}
	c.CloseDropped = false
	if strings.Contains(refined(c), "close") {
		t.Errorf("a refine with no close beside it speaks of one:\n%s", refined(c))
	}
}
