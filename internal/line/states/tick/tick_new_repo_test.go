package tick

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// notCopied is a forge whose workflows named in gone are not in the
// repository: GitHub answers their runs' listing 404.
type notCopied struct {
	*forge.Fake
	gone []string
}

func (f notCopied) RunsSince(wf string, since time.Time) ([]forge.Run, error) {
	if slices.Contains(f.gone, wf) {
		return nil, errors.New("HTTP 404: Not Found (" + wf + ")")
	}
	return f.Fake.RunsSince(wf, since)
}

// A new repository lists no timed job of a workflow not copied
// Given a new repository, no run yet, nothing set, whose clone holds the
// loop but not the develop, gardening, merge nor sample workflow,
// When a beat runs the tick,
// Then the reconcile alone is listed, every tick: its runs not read, no
// gap can be kept, and a timer that runs the reconcile itself goes on as
// before (the loop holds a start the forge says is not there); the
// timed jobs are not listed; each listing not read is said, and the
// tick does not fail.
func TestDueNewRepositoryListsNoJobOfAWorkflowNotCopied(t *testing.T) {
	o := setUp(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n", 0, nil, "")
	gone := []string{"workline-develop.yml", "workline-gardening.yml", "workline-merge.yml", "workline-sample.yml"}
	o.Forge = notCopied{o.Forge.(*forge.Fake), gone}
	r := Due(o)
	if len(r.Items) != 1 || r.Items[0].Job != "reconcile" || r.Items[0].Why != "every tick" {
		t.Errorf("listed %v; want the reconcile alone, every tick; said %v", r.Items, r.Said)
	}
	for _, wf := range gone {
		if !slices.ContainsFunc(r.Unread, func(s string) bool { return strings.Contains(s, wf) && strings.Contains(s, "404") }) {
			t.Errorf("%s's runs not read, not said: unread %v", wf, r.Unread)
		}
	}
}
