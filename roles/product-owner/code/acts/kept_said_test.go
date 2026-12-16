package acts

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Acts no longer kept are said: Given more acts than the record keeps,
// When one more is recorded, Then the oldest go and the run says so,
// the act left unwatched named by its issue.
func TestRecordTrimmedIsSaid(t *testing.T) {
	p := &Plan{config: record.Config{Level: record.Normal}, issues: map[int]forge.Issue{}}
	for i := 1; i <= doneMax+1; i++ {
		p.issues[i] = forge.Issue{ID: i, Title: "t"}
		p.recordDone(record.Proposal{Do: "rename", Issue: i, Title: "new"})
	}
	if len(p.Record.Done) != doneMax || len(p.Findings) != 1 || p.Findings[0].Rule != "act-unwatched" || p.Findings[0].Where != "#1" {
		t.Fatalf("kept %d, said %+v", len(p.Record.Done), p.Findings)
	}
	for i := 1; i <= didMax+1; i++ {
		p.recordDid(record.Proposal{Do: "ready", Issue: i})
	}
	if len(p.Record.Did) != didMax || !strings.Contains(p.Findings[len(p.Findings)-1].Message, "1 older acts") {
		t.Errorf("kept %d, said %+v", len(p.Record.Did), p.Findings[len(p.Findings)-1])
	}
}
