package record

import (
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// ScenariosNoneSilent says an issue's Validation is prose, no scenario
// the tester reads (#1019). It opened the word an older engine left on an
// issue it held in refine for it; no ready is held on it now: the
// product owner or the tester rewrites it, the spec reviewer reads the
// rewrite.
var ScenariosNoneSilent = "its " + worktext.Name(worktext.Validation) + " names no scenario the tester reads"

// HeldForScenarios says whether the product owner's word on an issue,
// written by an older engine, is that it held it for its Validation's
// scenarios: cleared at its next write, never read as a hold.
func HeldForScenarios(silent string) bool {
	return strings.HasPrefix(silent, ScenariosNoneSilent)
}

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
