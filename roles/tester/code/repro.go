package tester

// A bug reproduced first (ADR-0060, decision 4): its tests must fail on
// the base, which removes any doubt that the bug is there, before any
// code fixes it. A bug whose every test passes on the base is not
// reproduced: no Draft, the issue keeps its state — never ready —,
// labelled workline:needs-repro, and its reporter is asked how to
// reproduce it, in the tester's one comment. Past the product owner's
// delay with no answer, the line blocks it, "not reproduced" (ADR-0059).
// Never another kind: a bug not shown is not turned into a feature.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/wording"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// notShown says whether a refused proof is a bug not reproduced: the
// issue is a bug, every blocking finding is a test green on the base,
// and so is each of its added new tests. One test red on the base shows
// the bug: a green one beside it is refused as any (test-green-on-base).
// One skipped there did not run: it shows nothing either way, refused as
// any, never a bug not reproduced.
func notShown(t task, proof verdict.Verdict, added int) bool {
	if kind, _ := record.KindOf(t.Labels); kind != record.KindBug {
		return false
	}
	green := 0
	for _, f := range proof.Findings {
		switch {
		case f.Level != "":
		case f.Rule == "test-green-on-base" && f.Message == greenOnBase:
			green++
		default:
			return false
		}
	}
	return green > 0 && green == added
}

// unreproduced ends the run of a bug its tests do not show on the base:
// no Draft, the mark workline:needs-repro put on, the reporter asked in
// the tester's one comment; the run passes, the issue in its state.
func unreproduced(runDir string, t task, intents []intent.Intention, proof verdict.Verdict) int {
	var green []string
	for _, f := range proof.Findings {
		if f.Rule == "test-green-on-base" {
			green = append(green, "`"+f.Where+"`")
		}
	}
	who := "its reporter"
	if t.Author != "" && !record.Bot(t.Author) {
		who = "@" + t.Author
	}
	why := fmt.Sprintf("each test written from its scenarios passes on the base, %s (%s): the bug does not show there, and a fix with no test that failed first proves nothing",
		wording.Short(t.Base), strings.Join(green, ", "))
	next := who + ", how do you reproduce it? The steps, the version and what you see, in a comment or in its steps. " +
		"With no answer within the product owner's delay (acts.ask.wait), the line blocks it as " + record.NotReproduced + "; it is never turned into a feature"
	body := record.Said("The tester", "could not reproduce this bug", why, next)
	label := map[string]any{"issue": t.Issue, "add": []string{record.LabelNeedsRepro}}
	if slices.Contains(t.Labels, record.LabelNeedsRepro) {
		label = nil // asked already: the mark's date, the delay's start, kept
	}
	intents = slices.DeleteFunc(intents, func(i intent.Intention) bool { return i.Kind == "note" || i.Kind == "patch" })
	if label != nil {
		intents = append(intents, intent.Intention{Kind: "label", Value: label})
	}
	intents = append(intents, intent.Intention{Kind: "comment", Value: map[string]any{"issue": t.Issue, "sticky": "issue", "body": body}})
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		return fail(err)
	}
	return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: "a bug not reproduced: its tests pass on the base; its reporter asked, no Draft",
		Findings: []verdict.Finding{{Rule: "bug-not-reproduced", Level: "warn", Where: fmt.Sprintf("#%d", t.Issue), Message: why}}})
}

// bugProof says why a proof kind does not fit a bug: only new tests, red
// on the base, show it (ADR-0060); "" when the issue is no bug, or the
// kind is none (no acceptance test applies: handed over to the developer, #1941).
func bugProof(t task, p record.Proof) string {
	if kind, _ := record.KindOf(t.Labels); kind != record.KindBug || p.Kind == record.KindNone || p.Kind == record.KindNewTests {
		return ""
	}
	return fmt.Sprintf("#%d is a bug: only a test that fails on the base shows it, never %s; write that test, or say none is possible", t.Issue, p.Kind)
}

// isBug says whether the issue is a bug.
func isBug(t task) bool {
	kind, _ := record.KindOf(t.Labels)
	return kind == record.KindBug
}

// toldOf says whether the agent was told in this run of a finding of
// rule: the feedback it answered names it.
func toldOf(runDir, rule string) bool {
	data, err := os.ReadFile(filepath.Join(runDir, "out", "feedback.md"))
	return err == nil && strings.Contains(string(data), rule)
}

// alreadyHolds says whether a refused proof of a feature is only its
// new tests passing on the base, none red: each a guard declared so, or
// all sent green again once told. The tester holds the base already does
// what the scenarios say: its green tests are returned, for the product
// owner to be asked; no Draft opens with no red test.
func alreadyHolds(runDir string, t task, proof verdict.Verdict, s Settings, newTests, written []string) ([]string, bool) {
	if isBug(t) {
		return nil, false
	}
	var green []string
	for _, f := range proof.Findings {
		switch {
		case f.Level != "":
		case f.Rule == "test-green-on-base" && f.Message == greenOnBase:
			green = append(green, f.Where)
		default:
			return nil, false
		}
	}
	if len(green) == 0 || len(green) != len(newTests) {
		return nil, false
	}
	if toldOf(runDir, "test-green-on-base") {
		return green, true
	}
	for _, id := range green {
		if !slices.ContainsFunc(s.guards, func(g string) bool { ids, _ := declaredIn(g, newTests, written); return slices.Contains(ids, id) }) {
			return nil, false
		}
	}
	return green, true
}

// heldNotes are the tester's notes in its own words: none an assumption.
func heldNotes(notes []string) []string {
	var words []string
	for _, n := range notes {
		if _, ok := strings.CutPrefix(strings.TrimSpace(n), assumesWord); !ok && strings.TrimSpace(n) != "" {
			words = append(words, strings.TrimSpace(n))
		}
	}
	return words
}

// saysHeld says whether the tester itself said, in a note, that the base
// already does what the issue asks: the engine never says it for it.
func saysHeld(notes []string) bool {
	return len(heldNotes(notes)) > 0
}

// heldReason is the tester's reason for an issue the base already does:
// its notes and its covers entries' reasons, in its words, then the
// tests that pass on the base, a fact.
func heldReason(notes []string, intents []intent.Intention, green []string) string {
	said := strings.Join(append(heldNotes(notes), reasons(intents)...), " ")
	return record.AlreadyTrue + said + " Its tests pass on the base already, so no Draft opens: " + codes(green) + "."
}
