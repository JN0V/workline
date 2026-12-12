package developer

import (
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"testing"
)

// The record the reviewer hides in its comment, one JSON list of its findings.
const findingsRecord = "<!-- workline:findings [{\"lens\":\"design\",\"holds\":\"warns\",\"where\":\"lib.sh:1\",\"severity\":\"Important\",\"text\":\"mul adds — it gives 5. Fix: multiply.\"}] -->\n"

// Record read: Given a reviewer comment with a record holding one
// Important finding, When the developer runs a round, Then it works on
// that finding.
func TestReviewRowsReadTheRecord(t *testing.T) {
	asked, nits := devmark.ReviewRows(findingsRecord)
	if nits != 0 || len(asked) != 1 {
		t.Fatalf("asked %+v, nits %d: want the record's one finding", asked, nits)
	}
	if a := asked[0]; a.Holds != "warns" || a.Lens != "design" || a.Where != "lib.sh:1" || a.Key != "design|lib.sh|mul adds" {
		t.Errorf("finding: %+v", a)
	}
}

// Reworded table: Given the same record and a table with other words,
// When the round runs, Then the result is the same.
func TestReviewRowsIgnoreTheTablesWords(t *testing.T) {
	reworded := "| Level | Area | Place | Remark |\n|---|---|---|---|\n" +
		"| high | design | `lib.sh:1` | something else entirely |\n" + findingsRecord
	want, _ := devmark.ReviewRows(findingsRecord)
	got, _ := devmark.ReviewRows(reworded)
	if len(want) != 1 || len(got) != 1 || got[0].Key != want[0].Key || got[0].Holds != want[0].Holds || got[0].Where != want[0].Where {
		t.Errorf("reworded table: %+v, want %+v", got, want)
	}
}

// No record: Given a comment with no record, When the round runs, Then
// the developer does nothing and says why.
func TestReviewRowsWithNoRecordAskNothing(t *testing.T) {
	table := "| | | Where | Finding |\n|---|---|---|---|\n" +
		"| warns | design | `lib.sh:1` | Important: mul adds — it gives 5. |\n"
	asked, nits := devmark.ReviewRows(table)
	if len(asked) != 0 || nits != 0 {
		t.Errorf("asked %+v, nits %d from a table alone: want nothing", asked, nits)
	}
}

// Mistyped field: Given a reviewer comment whose record has one row with a
// number in where, and a valid blocking finding, When the developer's merge
// check reads it, Then it says the findings cannot be read, or it lists the
// valid blocking finding as open.
func TestReviewRowsMistypedWhereIsNeverHidden(t *testing.T) {
	comment := "<!-- workline:findings [" +
		`{"lens":"correctness","holds":"blocks","where":"lib.sh:2","severity":"Important","text":"mul adds — it gives 5. Fix: multiply."},` +
		`{"lens":"design","holds":"warns","where":7,"severity":"Nit","text":"name the operands"}` +
		"] -->\n"
	if why := devmark.RecordUnread(comment); why != "" {
		return // said unread: the merge check holds, never reads no finding open
	}
	asked, _ := devmark.ReviewRows(comment)
	listed := false
	for _, a := range asked {
		if a.Holds == "blocks" && a.Lens == "correctness" && a.Where == "lib.sh:2" {
			listed = true
		}
	}
	if !listed {
		t.Errorf("RecordUnread says it reads, and ReviewRows lists %+v: the valid blocking finding is hidden", asked)
	}
}
