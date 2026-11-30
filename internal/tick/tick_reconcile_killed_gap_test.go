package tick

import (
	"slices"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// The tick still keeps the gap
// Given a reconcile the quota killed 5 minutes ago (started, never
// succeeded),
// When the loop beats,
// Then the tick starts no reconcile before the gap ends, and one after.
func TestDueReconcileKeepsItsGapAfterAKilledRun(t *testing.T) {
	for _, c := range []struct {
		age time.Duration
		due bool
	}{
		{5 * time.Minute, false},
		{15*time.Minute - time.Second, false},
		{15*time.Minute + time.Second, true},
	} {
		killed := run("workline develop reconcile", "workline-develop.yml", "completed", now.Add(-c.age).Format(time.RFC3339))
		r := Due(setUp(t, reconcileConfig, 0, []forge.Run{killed}, ""))
		if got := slices.Contains(jobsOf(r), "reconcile"); got != c.due {
			t.Errorf("a reconcile killed %s ago: reconcile listed %v, want %v; said %v", c.age, got, c.due, r.Said)
		}
	}
}
