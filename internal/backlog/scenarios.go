package backlog

import (
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// ScenariosNoneSilent opens the product owner's word on an issue it holds
// in refine, its Validation prose, no scenario the tester reads (#1019):
// ready, it would skip its tests without a word.
var ScenariosNoneSilent = "its " + worktext.Name(worktext.Validation) + " names no scenario the tester reads"

// HeldForScenarios says whether the product owner's word on an issue is
// that it holds it for its Validation's scenarios.
func HeldForScenarios(silent string) bool {
	return strings.HasPrefix(silent, ScenariosNoneSilent)
}

// rewritesOwn closes that word when the Validation is the role's own text,
// its to rewrite (Revisable); a person's otherwise.
const RewritesOwn = "; the text is the product owner's own"

// ScenariosUnread says whether an issue's Validation names no scenario the
// tester reads — prose (#1019); Given / When / Then with no name is read,
// named by its Then —, and whether it is the
// role's to rewrite: its own draft or text, or one its writer marked
// `Draft:`, never a person's (Revisable). An empty Validation is not:
// it is missing (NotReady).
func ScenariosUnread(is forge.Issue, st *State) (unread, own bool) {
	v := worktext.ByMeaning(is.Body)[worktext.Validation]
	if strings.TrimSpace(Markup.ReplaceAllString(v.Text, "")) == "" || len(worktext.Scenarios(v.Text)) > 0 {
		return false, false
	}
	return true, len(Revisable(is, st, &SpecReview{In: []string{v.Heading}})) > 0
}

// scenariosUnreadSaid is what the issue's state tells a person of it: why
// it waits in refine, and who rewrites its Validation, how.
func scenariosUnreadSaid(silent string) string {
	next := "a person accepts named scenarios the product owner proposes from its words, when it proposes them (" + LabelAccepted + "), or rewrites each scenario of its " +
		worktext.Name(worktext.Validation) + " as " + worktext.ScenarioForm + ", or as a `Scenario: <name>` line with its Given / When / Then below; it then goes to its tests"
	if strings.HasSuffix(silent, RewritesOwn) {
		next = "the product owner rewrites its " + worktext.Name(worktext.Validation) + ", each scenario " + worktext.ScenarioForm +
			"; or a person does; it then goes to its tests"
	}
	return Said("The product owner", "leaves this issue in refine: no test would be written first", strings.TrimSuffix(silent, RewritesOwn), next)
}

// markedDraft opens a section its writer marked unfinished: `Draft:`, bold
// or not, on its first line.
var markedDraft = regexp.MustCompile(`(?i)^(?:\*\*|__)?draft\s*:`)

// MarkedDraft says whether the section of meaning m in body opens with
// `Draft:` (#1019): its writer, a person or an import, said it is not
// final. It is not ready until it is rewritten — the role may, Rewritable
// — or a person accepts it (workline:accepted); never taken as written.
func MarkedDraft(body string, m worktext.Meaning) bool {
	text := strings.TrimSpace(Markup.ReplaceAllString(worktext.ByMeaning(body)[m].Text, ""))
	return DraftedMeaning(m) && markedDraft.MatchString(text)
}
