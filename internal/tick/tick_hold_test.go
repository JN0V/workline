package tick

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// budgetLeft is the fake forge, its job token's quota as given.
type budgetLeft struct {
	*forge.Fake
	left, limit int
}

func (b budgetLeft) Budget() (forge.Budget, error) {
	return forge.Budget{Resource: "core", Remaining: b.left, Limit: b.limit, Reset: time.Date(2026, 11, 16, 3, 0, 0, 0, time.UTC)}, nil
}

// TestHeavyHeldWhenLow: under 30% of the job token's calls left, every
// timed job but the reconcile, the backlog run and the merge (#2534) is
// held, and said with the calls left and the reset, and takes no beat,
// the merge taking the beat; at 30% and over,
// listed one a beat (#2459): the first due, the docs, the merge and the
// sample said to wait for a later beat, not held (#2460).
func TestHeavyHeldWhenLow(t *testing.T) {
	config := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	for _, c := range []struct {
		left int
		want []string
		held bool
	}{
		{250, []string{"reconcile", "merge"}, true},
		{299, []string{"reconcile", "merge"}, true},
		{300, []string{"reconcile", "docs"}, false},
		{600, []string{"reconcile", "docs"}, false},
	} {
		o := setUp(t, config, 10, nil, "")
		o.Forge = budgetLeft{o.Forge.(*forge.Fake), c.left, 1000}
		r := Due(o)
		got := jobsOf(r)
		got = slices.DeleteFunc(got, func(j string) bool { return j == "backlog" || j == "nightly" || j == "seeds" })
		slices.Sort(got[1:])
		if !slices.Equal(got, c.want) {
			t.Errorf("%d left: jobs %v, want %v; said %v", c.left, got, c.want, r.Said)
		}
		held := slices.ContainsFunc(r.Said, func(s string) bool {
			return strings.HasPrefix(s, "sample: ") && strings.Contains(s, "held") && strings.Contains(s, "resets at 2026-11-16 03:00 UTC")
		})
		if held != c.held {
			t.Errorf("%d left: the sample said held %v, want %v; said %v", c.left, held, c.held, r.Said)
		}
		waits := slices.Contains(r.Said, "sample: waits for a later beat")
		if waits == c.held {
			t.Errorf("%d left: the sample said to wait for a later beat %v, want %v; said %v", c.left, waits, !c.held, r.Said)
		}
	}
}

// TestSeedsNotHeldWhenLow: the simulator's seeds cost none of the job
// token's calls; under 30% left, they are listed all the same, beside the
// merge, and never said held.
func TestSeedsNotHeldWhenLow(t *testing.T) {
	config := "routing: {events: {schedule: [product-owner]}, wip: {ready: 10}, timed: {seeds: {at: \"0 1 * * *\"}}}\n"
	o := setUp(t, config, 10, nil, "")
	o.Forge = budgetLeft{o.Forge.(*forge.Fake), 100, 1000}
	r := Due(o)
	if got := jobsOf(r); !slices.Contains(got, "seeds") || !slices.Contains(got, "merge") {
		t.Errorf("10%% left: jobs %v, want the seeds beside the merge; said %v", got, r.Said)
	}
	if slices.ContainsFunc(r.Said, func(s string) bool { return strings.HasPrefix(s, "seeds: ") }) {
		t.Errorf("10%% left: the seeds said held or waiting: %v", r.Said)
	}
}
