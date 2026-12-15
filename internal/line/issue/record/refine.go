package record

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
)

// Layout is the order the role writes an issue's sections in, the table's
// (worktext.Headings): the person's part above a thematic break, the builder's
// below it. The example and the steps are never required.
func Layout() []worktext.Meaning { return worktext.Headings.Meanings() }

// Builder says whether a section is of the builder's part, below the break.
func Builder(m worktext.Meaning) bool { return worktext.Headings.Builder(m) }

// DraftedMeaning says whether the role writes a section as a draft, a person's to
// state: the person's part.
func DraftedMeaning(m worktext.Meaning) bool { return m != "" && !Builder(m) }

// Drafted says whether the role writes a section, by its heading, as a
// draft, a person's to make theirs: the need and how it is accepted, an
// example, the steps to reproduce. Not marked a draft, it is a person's.
func Drafted(name string) bool { return DraftedMeaning(worktext.MeaningOf(name)) }

// Text is the text a refine gives a section, by its meaning: the fields of
// a refine are named by meaning.
func (c Proposal) Text(m worktext.Meaning) string {
	switch m {
	case worktext.Need:
		return c.Need
	case worktext.Example:
		return c.Example
	case worktext.Steps:
		return c.Steps
	case worktext.Validation:
		return c.Validation
	case worktext.Verification:
		return c.Verification
	case worktext.Scope:
		return c.Scope
	}
	return ""
}

// SetText sets the text c gives the section of meaning m.
func (c *Proposal) SetText(m worktext.Meaning, text string) {
	switch m {
	case worktext.Need:
		c.Need = text
	case worktext.Example:
		c.Example = text
	case worktext.Steps:
		c.Steps = text
	case worktext.Validation:
		c.Validation = text
	}
}

// corrected says what accepting a correction does: the sections replaced,
// a person's text kept until then.
func corrected(c Proposal) string {
	return "Replace its " + And(c.Correct) + " with the corrected text below; what is there stays until a person says yes."
}

// Named is the heading names give meaning m, or the one it is written under.
func Named(names []string, m worktext.Meaning) string {
	if n, ok := worktext.Headings.In(names, m); ok {
		return n
	}
	return worktext.Name(m)
}

// IsDraft says whether an issue's section is still the role's draft: its
// text marked so, and as the role wrote it (the state's `wrote`) — one a
// person edited is theirs, the marker left in it or not. A draft written
// before the role kept its digest is told by its marker alone.
func IsDraft(body string, m worktext.Meaning, st *State) bool {
	text := worktext.ByMeaning(body)[m].Text
	if !DraftedMeaning(m) || !strings.Contains(text, DraftMarker) {
		return false
	}
	_, wrote := st.wrote(m)
	return wrote == "" || wrote == BodyDigest(text)
}

// HasDraft says whether an issue's body holds a draft of the role's still.
func HasDraft(body string, st *State) bool {
	return slices.ContainsFunc(Layout(), func(m worktext.Meaning) bool { return IsDraft(body, m, st) })
}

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

// NotWritten says each draft a refine left out for saying again what is
// above it, in a sentence of its own (ADR-0039, amended).
func NotWritten(c Proposal) []string {
	var out []string
	for _, n := range c.Repeated {
		out = append(out, fmt.Sprintf("Not written: the %s, which said again what is above it.", n))
	}
	return out
}
