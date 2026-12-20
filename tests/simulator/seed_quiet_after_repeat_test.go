package simulator

import (
	"slices"
	"testing"
)

// TestRepeatQuestionJudged: Given a person who answers two ticks late
// and the product owner's agent waiting three times, When it judges its
// question, asked and answered before, a repeat, Then the line goes quiet
// within K (#3181).
func TestRepeatQuestionJudged(t *testing.T) {
	i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == "trial-33" })
	if i < 0 {
		t.Fatal("no trace named trial-33")
	}
	tr := traces[i]
	tr.who = parsePerson("2")
	script := parseScript("needs-person,waiting,waiting,waiting,progress,progress,progress,waiting")
	if f, log := runTrace(t, tr, script, checks{all: true, skip: []string{pEnd}, known: true}); f != nil {
		t.Errorf("%s\n%s", f, log)
	}
}

// TestSeed1797726327: Given seed 1797726327, When TestSeeds runs it, Then
// quiet-within-k holds (#3181).
func TestSeed1797726327(t *testing.T) {
	t.Setenv("SIM_TRACE", "")
	t.Setenv("SIM_SCRIPT", "")
	t.Setenv("SIM_SEED", "1797726327")
	TestSeeds(t)
}
