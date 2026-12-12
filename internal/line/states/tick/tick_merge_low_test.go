package tick

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// An accepted pull request merges
// Given 25 % of the job token left and a green pull request with
// `workline:accepted`, the merge's gap passed and the weekly sample due,
// When the next beat runs (the tick),
// Then the merge job is listed, the reconcile with it, and the sample is
// held and said held.
func TestAcceptedPullRequestMergesWhenTheTokenRunsLow(t *testing.T) {
	config := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n"
	// The docs ran; the merge ran an hour ago (its gap, 60 minutes, passed);
	// the sample did not run since its time.
	runs := []forge.Run{done[1], run("workline merge", "workline-merge.yml", "completed", "2026-11-16T01:19:00Z")}
	o := setUp(t, config, 10, runs, "")
	o.Forge = budgetLeft{o.Forge.(*forge.Fake), 250, 1000}
	r := Due(o)
	got := jobsOf(r)
	slices.Sort(got)
	if want := []string{"merge", "reconcile"}; !slices.Equal(got, want) {
		t.Errorf("25%% left: jobs %v, want %v; said %v", got, want, r.Said)
	}
	held := slices.ContainsFunc(r.Said, func(s string) bool {
		return strings.HasPrefix(s, "sample: ") && strings.Contains(s, "held")
	})
	if !held {
		t.Errorf("the sample is not said held at 25%% left; said %v", r.Said)
	}
}
