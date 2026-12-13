package states

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// noClaims is a backlog with no merge request open: no claim holds a
// file, no tester's Draft stands for a test.
type noClaims struct{ forge.Backlog }

func (noClaims) ListMergeRequests() ([]forge.MergeRequest, error) { return nil, nil }

// TestReadyBelowTarget: Ready under its limit asks for a backlog run
// (#1549), at or above it does not; neither with Ready's limit lifted, nor
// with the product owner off the schedule line. An issue waiting on
// another one is not counted, as the gate into Ready does not count it
// (#2708).
func TestReadyBelowTarget(t *testing.T) {
	ready := func(n, waiting int) []forge.Issue {
		open := []forge.Issue{{ID: 100, Labels: []string{"workline:developing"}}}
		for i := range n {
			is := forge.Issue{ID: i + 1, Labels: []string{"workline:ready"}}
			if i < waiting {
				is.BlockedBy = []int{100}
			}
			open = append(open, is)
		}
		return open
	}
	po := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	for _, c := range []struct {
		name, config   string
		ready, waiting int
		want           bool
		counted        int
	}{
		{"9 of 10", po, 9, 0, true, 9},
		{"10 of 10", po, 10, 0, false, 10},
		{"11 of 10", po, 11, 0, false, 11},
		{"22 of 10, 15 waiting on another issue", po, 22, 15, true, 7},
		{"12 of 10, 2 waiting on another issue", po, 12, 2, false, 10},
		{"the shipped limit, 5", "routing: {events: {schedule: [product-owner], issue: [tester, developer]}}\n", 4, 0, true, 4},
		{"Ready's limit lifted", "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 0}}\n", 0, 0, false, 0},
		{"no product owner on the schedule", "routing: {events: {issue: [tester, developer]}, wip: {ready: 10}}\n", 0, 0, false, 0},
	} {
		got, n, err := readyBelow(lineConfig(t, c.config), noClaims{}, newTally(), ready(c.ready, c.waiting))
		if err != nil || got != c.want || n != c.counted {
			t.Errorf("%s: readyBelow = %v, %d, %v; want %v, %d", c.name, got, n, err, c.want, c.counted)
		}
	}
}
