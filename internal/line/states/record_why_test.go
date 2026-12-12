package states

import (
	"testing"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
)

// The wake's counts read a block's reason from the record the line
// writes (#2679): the two stay in step.
func TestBlockedWhyReadsTheRecord(t *testing.T) {
	r := Record{State: BlockedState, Why: "the developer's proof stayed red: <x> & \"y\"", V: recordV}
	comment := forge.Marker("sticky="+recordKey) + "\n" + recordBody(r, "")
	if got := backlog.BlockedWhy([]string{comment}); got != r.Why {
		t.Errorf("BlockedWhy = %q, want %q", got, r.Why)
	}
}
