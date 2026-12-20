package simulator

import (
	"slices"
	"testing"
)

// TestRepeatQuestionJudged: Given a person who answers two ticks late
// and the product owner's agent waiting or needing that person again,
// When it judges its question, asked before, a repeat, Then the line goes
// quiet within K (#3181).
func TestRepeatQuestionJudged(t *testing.T) {
	i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == "trial-33" })
	if i < 0 {
		t.Fatal("no trace named trial-33")
	}
	for _, script := range []string{
		"needs-person,waiting,waiting,waiting,progress,progress,progress,waiting",
		"needs-person,needs-person,waiting,waiting,progress,progress,progress,waiting",
		"needs-person,needs-person,needs-person,waiting,progress,progress,progress,waiting",
	} {
		t.Run(script, func(t *testing.T) {
			tr := traces[i]
			tr.who = parsePerson("2")
			if f, log := runTrace(t, tr, parseScript(script), checks{all: true, skip: []string{pEnd}, known: true}); f != nil {
				t.Errorf("%s\n%s", f, log)
			}
		})
	}
}

// TestRepeatQuestionSeeds: Given the seeds that drew it, When TestSeeds
// runs each, Then quiet-within-k holds (#3181).
func TestRepeatQuestionSeeds(t *testing.T) {
	for _, seed := range []string{"1797726327", "47327347"} {
		t.Run(seed, func(t *testing.T) {
			t.Setenv("SIM_TRACE", "")
			t.Setenv("SIM_SCRIPT", "")
			t.Setenv("SIM_SEED", seed)
			TestSeeds(t)
		})
	}
}
