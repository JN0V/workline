package simulator

import (
	"slices"
	"testing"
)

// TestAskedAgainLeavesAStatus: Given the product owner asking again a
// question its reporter answered two ticks late, When the line runs,
// Then needs-input-on-its-source does not fail: refused, the answer held,
// the issue waits on the next run, then is due (#3153).
func TestAskedAgainLeavesAStatus(t *testing.T) {
	for _, r := range []struct{ trace, script string }{
		{"trial-4-fresh", "needs-person,needs-person"},
		{"trial-4-fresh", "needs-person,malformed,needs-engine,waiting,needs-person"},
		{"workline-1002", "needs-person,malformed,needs-person"},
	} {
		t.Run(r.trace+"/"+r.script, func(t *testing.T) {
			i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == r.trace })
			if i < 0 {
				t.Fatalf("no trace named %s", r.trace)
			}
			tr := traces[i]
			tr.who = parsePerson("2")
			if f, log := runTrace(t, tr, parseScript(r.script), checks{all: true, skip: []string{pEnd}, known: true}); f != nil {
				t.Errorf("%s\n%s", f, log)
			}
		})
	}
}

// TestAskedAgainSeeds: Given the seeds that drew it, When TestSeeds runs
// each, Then none fails (#3153).
func TestAskedAgainSeeds(t *testing.T) {
	for _, seed := range []string{"1797620113", "1797621453", "1797621613", "1797621977"} {
		t.Run(seed, func(t *testing.T) {
			t.Setenv("SIM_TRACE", "")
			t.Setenv("SIM_SCRIPT", "")
			t.Setenv("SIM_SEED", seed)
			TestSeeds(t)
		})
	}
}
