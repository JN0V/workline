package line

import (
	"os"
	"testing"

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
)

// A merge request's run of the line waits for the forge's rate as an
// issue's does (#2377): its calls refused for the quota wait for a reset
// within BudgetWaitMax, not 60 s; a run on no merge request, a person's
// push, is left its minute.
func TestMergeRequestRunWaitsForTheRate(t *testing.T) {
	for _, c := range []struct {
		name   string
		target *forge.Target
		want   string
	}{
		{"a person's push", nil, ""},
		{"a merge request's run", &forge.Target{Kind: "merge-request", ID: 1}, BudgetWaitMax.String()},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(forge.RateWaitEnv, "") // set by the run, put back after
			_ = os.Unsetenv(forge.RateWaitEnv)
			RunWith("merge-request", engine.Options{Repo: t.TempDir(), Forge: "none", Target: c.target}, &Gates{})
			if got := os.Getenv(forge.RateWaitEnv); got != c.want {
				t.Errorf("%s = %q, want %q", forge.RateWaitEnv, got, c.want)
			}
		})
	}
}
