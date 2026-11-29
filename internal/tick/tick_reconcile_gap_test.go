package tick

import (
	"slices"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// reconcileConfig is the project's own: the reconcile 15 minutes apart.
const reconcileConfig = "routing: {events: {issue: [tester, developer]}, timed: {reconcile: {gap: 15}, docs: off, merge: off, sample: off}}\n"

// reconcileEnded is a reconcile run that succeeded, ended age before now.
func reconcileEnded(age time.Duration) forge.Run {
	return succeeded(run("workline develop reconcile", "workline-develop.yml", "completed", now.Add(-age).Format(time.RFC3339)))
}

// The tick decides the reconcile
// Given the loop beating every 180 s and the reconcile 15 min apart,
// When 15 min have passed since the last reconcile ended,
// Then the next beat lists the reconcile, and no beat lists one sooner.
func TestDueReconcileOnlyAfterItsGap(t *testing.T) {
	beat := 180 * time.Second
	for _, c := range []struct {
		age time.Duration
		due bool
	}{
		{1 * beat, false},
		{2 * beat, false},
		{3 * beat, false},
		{4 * beat, false},
		{15*time.Minute - time.Second, false},
		{15*time.Minute + time.Second, true},
		{15*time.Minute + beat, true},
	} {
		r := Due(setUp(t, reconcileConfig, 0, []forge.Run{reconcileEnded(c.age)}, ""))
		if got := slices.Contains(jobsOf(r), "reconcile"); got != c.due {
			t.Errorf("the last reconcile ended %s ago: reconcile listed %v, want %v; said %v", c.age, got, c.due, r.Said)
		}
	}
}

// A missed step is still found
// Given an issue whose step is due and that no event started,
// When the next reconcile runs, 15 min and one beat (180 s) after the last
// ended,
// Then the issue's step is listed to start; within the gap it is not.
func TestDueMissedStepFoundWithinGapAndBeat(t *testing.T) {
	for _, c := range []struct {
		name  string
		age   time.Duration
		found bool
	}{
		{"within the gap", 12 * time.Minute, false},
		{"a gap and a beat after the last ended", 15*time.Minute + 180*time.Second, true},
	} {
		o := setUp(t, reconcileConfig, 1, []forge.Run{reconcileEnded(c.age)}, "")
		o.Issues = true
		r := Due(o)
		found := slices.ContainsFunc(r.Items, func(it Item) bool { return it.Job == "develop" && it.Target == "#1" })
		if found != c.found {
			t.Errorf("%s: the due issue's step listed %v, want %v; items %v, said %v, unread %v", c.name, found, c.found, r.Items, r.Said, r.Unread)
		}
	}
}
