package tick

import (
	"slices"
	"testing"
)

// A backlog run that failed is not started again at once
// Given Ready below its target, nothing set, and a `workline gardening
// backlog` run that failed 10 minutes ago, Ready unmoved since,
// When the tick runs,
// Then the backlog is not listed: the failed run is the last backlog
// run, and one starts again only when Ready moves. A loop would
// otherwise start a failing backlog run every few minutes.
func TestDueFailedBacklogRunNotStartedAgain(t *testing.T) {
	po := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	failed := run("workline gardening backlog", "workline-gardening.yml", "completed", "2026-11-16T02:10:00Z")
	r := Due(setUp(t, po, 6, append(slices.Clone(done), failed), ""))
	if got := jobsOf(r); slices.Contains(got, "backlog") {
		t.Errorf("jobs %v; want no backlog, its last run failed and Ready did not move; said %v", got, r.Said)
	}
}
