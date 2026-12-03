package simulator

import (
	"slices"
	"testing"
)

// seedRun runs the trace the seed draws, under the seed's outcomes, held
// to what TestSeeds holds it to, and returns the first property broken.
func seedRun(t *testing.T, seed int64) (*failure, string) {
	t.Helper()
	want := pending(t)
	var runs []trace
	for _, tr := range traces {
		if tr.by == nil && !tr.replay && tr.tokens == nil {
			runs = append(runs, tr)
		}
	}
	tr := runs[int(seed)%len(runs)]
	c := checks{all: true, skip: []string{pEnd}, known: true}
	if len(want[tr.name]) > 0 {
		f, _ := runTrace(t, tr, nil, checks{all: true})
		if f == nil {
			t.Fatalf("%s is pending, and breaks nothing", tr.name)
		}
		c = checks{only: slices.DeleteFunc(slices.Clone(seeded), func(p string) bool { return slices.Contains(want[tr.name], p) }), until: f.Tick, known: true}
	}
	f, log := runTrace(t, tr, scriptOf(seed), c)
	return f, tr.name + "\n" + log
}

// TestNeedsEngineAfterMachineError: Given the seeded run SIM_TRACE=workline-1002
// SIM_SCRIPT="progress,needs-engine,machine-error,needs-engine", When the
// seeds are run, Then it passes: after the tester's second needs-engine,
// the closed #1002 is Due, or Waiting on a person with the files given before.
func TestNeedsEngineAfterMachineError(t *testing.T) {
	i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == "workline-1002" })
	if i < 0 {
		t.Fatal("no trace named workline-1002")
	}
	f, log := runTrace(t, traces[i], parseScript("progress,needs-engine,machine-error,needs-engine"), checks{all: true, skip: []string{pEnd}, known: true})
	if f != nil {
		t.Errorf("%s\n%s", f, log)
	}
}

// TestSeed45750604797: Given SIM_SEED=45750604797, When the seeds are run,
// Then no property fails.
func TestSeed45750604797(t *testing.T) {
	if f, log := seedRun(t, 45750604797); f != nil {
		t.Errorf("%s\n%s", f, log)
	}
}

// TestSeed45935763991: Given SIM_SEED=45935763991, When the seeds are run,
// Then it passes.
func TestSeed45935763991(t *testing.T) {
	if f, log := seedRun(t, 45935763991); f != nil {
		t.Errorf("%s\n%s", f, log)
	}
}

// TestSeed46104262233SameInput: Given SIM_SEED=46104262233, When the seeds
// are run, Then the same-input property does not fail: the tester does not
// run again on the same input after a needs-engine.
func TestSeed46104262233SameInput(t *testing.T) {
	if f, log := seedRun(t, 46104262233); f != nil && f.Property == pI2 {
		t.Errorf("%s\n%s", f, log)
	}
}
