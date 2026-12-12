package tick

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// budgetUnread is a forge whose rate_limit read fails: the fake forge in
// all else.
type budgetUnread struct{ *forge.Fake }

func (budgetUnread) Budget() (forge.Budget, error) {
	return forge.Budget{}, errors.New("HTTP 502")
}

// No read, no hold
// Given the rate_limit read failing and the sample due,
// When the tick runs,
// Then it lists the sample as it does with no budget, and says the read
// failed.
func TestNoReadNoHold(t *testing.T) {
	config := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	runs := []forge.Run{done[0], done[1]} // the merge and the docs ran; the sample did not
	o := setUp(t, config, 10, runs, "")
	o.Forge = budgetUnread{o.Forge.(*forge.Fake)}
	r := Due(o)
	if got := jobsOf(r); !slices.Equal(got, []string{"reconcile", "sample"}) {
		t.Errorf("jobs %v, want the reconcile and the sample; said %v, unread %v", got, r.Said, r.Unread)
	}
	said := slices.ContainsFunc(slices.Concat(r.Said, r.Unread), func(s string) bool { return strings.Contains(s, "HTTP 502") })
	if !said {
		t.Errorf("the failed read is not said: said %v, unread %v", r.Said, r.Unread)
	}
}
