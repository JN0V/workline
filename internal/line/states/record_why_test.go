package states

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// The wake's counts read a block's reason from the record the line
// writes (#2679): the two stay in step.
func TestBlockedWhyReadsTheRecord(t *testing.T) {
	r := Record{State: BlockedState, Why: "the developer's proof stayed red: <x> & \"y\"", V: recordV}
	comment := forge.Marker("sticky="+recordKey) + "\n" + recordBody(r, "")
	if got := record.BlockedWhy([]string{comment}); got != r.Why {
		t.Errorf("BlockedWhy = %q, want %q", got, r.Why)
	}
}
