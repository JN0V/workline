package tick

import (
	"slices"
	"testing"
	"time"
)

// The shipped gap runs from the last reconcile's end
// Given nothing set for the reconcile, and a reconcile that started 16
// minutes ago and ended 4 minutes ago,
// When the tick runs,
// Then no reconcile is listed: 15 minutes have not passed since it ended.
func TestDueReconcileGapFromItsEnd(t *testing.T) {
	po := "routing: {events: {issue: [tester, developer]}, wip: {ready: 10}}\n"
	long := succeeded(run("workline develop reconcile", "workline-develop.yml", "completed", now.Add(-16*time.Minute).Format(time.RFC3339)))
	long.Updated = now.Add(-4 * time.Minute).Format(time.RFC3339)
	r := Due(setUp(t, po, 10, append(slices.Clone(done), long), ""))
	if got := jobsOf(r); slices.Contains(got, "reconcile") {
		t.Errorf("jobs %v; want no reconcile, the last ended 4 min ago; said %v", got, r.Said)
	}
	ended := succeeded(run("workline develop reconcile", "workline-develop.yml", "completed", now.Add(-40*time.Minute).Format(time.RFC3339)))
	ended.Updated = now.Add(-16 * time.Minute).Format(time.RFC3339)
	r = Due(setUp(t, po, 10, append(slices.Clone(done), ended), ""))
	if got := jobsOf(r); !slices.Contains(got, "reconcile") {
		t.Errorf("jobs %v; want the reconcile, the last ended 16 min ago; said %v", got, r.Said)
	}
}
