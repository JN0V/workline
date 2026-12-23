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

// A new repository lists no job whose workflow it has not copied
// Given a new repository, no run yet, nothing set, whose clone holds the
// loop but not the develop, gardening, merge nor sample workflow,
// When a beat runs the tick,
// Then no job is listed, the reconcile with its shipped gap among them:
// the loop dispatches nothing that would fail at every beat; each
// listing not read is said, and the tick does not fail.
func TestDueNewRepositoryListsNoJobOfAWorkflowNotCopied(t *testing.T) {
	o := setUp(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n", 0, nil, "")
	gone := []string{"workline-develop.yml", "workline-gardening.yml", "workline-merge.yml", "workline-sample.yml"}
	o.Forge = notCopied{o.Forge.(*forge.Fake), gone}
	r := Due(o)
	if len(r.Items) != 0 {
		t.Errorf("listed %v; want none, their workflows not copied; said %v", jobsOf(r), r.Said)
	}
	for _, wf := range []string{"workline-develop.yml", "workline-merge.yml", "workline-sample.yml"} {
		if !slices.ContainsFunc(r.Unread, func(s string) bool { return strings.Contains(s, wf) && strings.Contains(s, "404") }) {
			t.Errorf("%s's runs not read, not said: unread %v", wf, r.Unread)
		}
	}
}
