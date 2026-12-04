package simulator

import (
	"slices"
	"testing"
)

// TestCatchUpAsProgress: Given SIM_TRACE=trial-19
// SIM_SCRIPT="progress,progress,broken", When the seeds are run, Then it
// passes: a record catching up from refine to ready is progress, its hops
// start again at 1, and the machine error that follows moves nothing.
func TestCatchUpAsProgress(t *testing.T) {
	i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == "trial-19" })
	if i < 0 {
		t.Fatal("no trace named trial-19")
	}
	f, log := runTrace(t, traces[i], parseScript("progress,progress,broken"), checks{all: true, skip: []string{pEnd}, known: true})
	if f != nil {
		t.Errorf("%s\n%s", f, log)
	}
}

// TestRunsSeedsHoldI3: Given SIM_SEED=47029788785, When the seeds are run,
// Then it passes; the other seeds of the nightly run that failed the same
// check, 47029789305, 47029789385 and 47029789445, pass too.
func TestRunsSeedsHoldI3(t *testing.T) {
	for _, seed := range []int64{47029788785, 47029789305, 47029789385, 47029789445} {
		if f, log := seedRun(t, seed); f != nil {
			t.Errorf("seed %d: %s\n%s", seed, f, log)
		}
	}
}
