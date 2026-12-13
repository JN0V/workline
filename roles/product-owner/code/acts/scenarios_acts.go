package acts

import (
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// ScenariosUnreadTask tells the agent, on an issue whose Validation no
// test can name, how it answers: a `refine` rewriting the Validation
// when it is its own, which the spec reviewer reads; a proposal of its
// scenarios otherwise, left for the person's yes. Nothing holds a ready
// on it: a person's prose goes to its tests as written, the tester
// naming its scenarios.
func ScenariosUnreadTask(own bool) string {
	s := "I" + record.ScenariosNoneSilent[1:] + ": rewrite it so a test names each. The form: each scenario a bullet " + worktext.ScenarioForm + ". "
	if own {
		return s + "It is yours to rewrite: answer with a `refine` giving its whole new " + worktext.Name(worktext.Validation) + " in that form, its meaning unchanged.\n"
	}
	return s + "It is a person's, never written over: propose its scenarios — a `refine` giving its whole " + worktext.Name(worktext.Validation) +
		" in that form, from their words, with `correct: [validation]`. It is proposed for their yes, theirs kept until then.\n"
}
