package backlog

import (
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// scenariosUnreadWhy is the reason said on an issue held for its unread
// scenarios.
func scenariosUnreadWhy(own bool) string {
	return record.ScenariosNoneSilent + map[bool]string{true: record.RewritesOwn}[own]
}

// ScenariosUnreadTask tells the agent, on an issue whose Validation no
// test can name, what holds it from ready and how it answers: a `refine`
// rewriting the Validation when it is its own; an `ask` otherwise.
func ScenariosUnreadTask(own bool) string {
	s := "I" + record.ScenariosNoneSilent[1:] + ", so no test can name one: it stays out of ready until it does. The form: each scenario a bullet " + worktext.ScenarioForm + ". "
	if own {
		return s + "It is yours to rewrite: answer with a `refine` giving its whole new " + worktext.Name(worktext.Validation) + " in that form, its meaning unchanged.\n"
	}
	return s + "It is a person's, never written over: propose its scenarios — a `refine` giving its whole " + worktext.Name(worktext.Validation) +
		" in that form, from their words, with `correct: [validation]`. It is proposed for their yes, theirs kept until then.\n"
}

// unreadStill says whether an issue held for its unread scenarios still
// is: in refine, its Validation as unread.
func unreadStill(is forge.Issue, st *record.State) bool {
	unread, _ := record.ScenariosUnread(is, st)
	return unread && !record.Readied(is)
}
