package acts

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
	line := refined(c, SourcesNamed)
	if !strings.Contains(line, "Not proposed: a close of it as done") || !strings.Contains(line, "refines it to what is left") {
		t.Errorf("the refine does not say the close dropped beside it:\n%s", line)
	}
	if strings.Contains(line, "Close it yourself") {
		t.Errorf("the refine's line advises a close:\n%s", line)
	}
	c.CloseDropped = false
	if strings.Contains(refined(c, SourcesNamed), "close") {
		t.Errorf("a refine with no close beside it speaks of one:\n%s", refined(c, SourcesNamed))
	}
}

// Given a refine whose Scope names files past the sources it keeps and
// a project setting sources-named to 8, When the refine is said on the
// issue, Then the line says past the first 8 files, the count set.
func TestRefineSaysTheSourcesNamedSet(t *testing.T) {
	c := record.Proposal{Do: "refine", Issue: 9, Added: []string{"Scope"}, SourcesLeft: []string{"a.go"}}
	if line := refined(c, 8); !strings.Contains(line, "past the first 8 files") {
		t.Errorf("the refine does not say the count set:\n%s", line)
	}
}

// Given a project setting sources-named to 8, When a refine whose Scope
// names files past it is recorded as the run does it, Then its line
// says past the first 8 files, the project's count, not the default.
func TestRefineRecordedSaysTheSourcesNamedSet(t *testing.T) {
	p := &Plan{config: record.Config{Level: record.Normal, SourcesNamed: 8}}
	p.recordDid(record.Proposal{Do: "refine", Issue: 9, Added: []string{"Scope"}, SourcesLeft: []string{"a.go"}})
	if len(p.Record.Did) != 1 || !strings.Contains(p.Record.Did[0].Line, "past the first 8 files") {
		t.Errorf("the refine recorded does not say the count set: %+v", p.Record.Did)
	}
}
