package backlog

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/work"
)

// Who it hurts is the Need: given an issue whose first line is
// `**Who it hurts:** …`, when the product owner reads it, then it counts as
// the Need and the issue is not said to lack one.
func TestBoldWhoItHurtsIsNotMissing(t *testing.T) {
	body := "**Who it hurts:** Ann, waiting nine minutes for a push.\n\n## Validation\n\nAnn pushes.\n\n---\n\n## Verification\n\nA test.\n\n## Scope\n\n`src/a.go`."
	if lacks := Missing(body); len(lacks) != 0 {
		t.Errorf("Missing = %v; want none", lacks)
	}
}

// Bold Validation is read: given a `**Validation:**` line followed by named
// Given / When / Then bullets, when the product owner refines, then that is
// the Validation and no second one is drafted.
func TestBoldValidationNotDraftedAgain(t *testing.T) {
	for _, label := range []string{"**Validation**", "**Validation:**"} {
		body := "## Need\n\nA.\n\n" + label + "\n\n- **Scenario: it passes**\n  - Given a\n  - When b\n  - Then c\n\n---\n\n## Verification\n\nC.\n\n## Scope\n\nD."
		got, added, kept := Refine(body, Proposal{Need: "N2.", Validation: "V2.", Scope: "S2."}, "product-owner")
		if got != body || added != nil || !slices.Contains(kept, "Validation") {
			t.Errorf("%s: Refine = %q, %v, kept %v; want the body as it is", label, got, added, kept)
		}
		if strings.Contains(got, "## Validation") {
			t.Errorf("%s: a second Validation heading was written", label)
		}
	}
}

// Bold Steps, Expected, Actual kept: given `**Steps to reproduce**`,
// `**Expected:**` and `**Actual:**` labels, when the product owner refines
// the issue, then they stay as written and none is drafted again.
func TestBoldStepsKeptWhenRefining(t *testing.T) {
	body := "**Who it hurts:** Ann.\n\n**Steps to reproduce**\n\n1. Run it.\n\n**Expected:** about 40 files.\n\n**Actual:** 18412 files.\n\n**Validation:**\n\n- Given a\n- When b\n- Then c\n\n---\n\n## Verification\n\nC.\n\n## Scope\n\nD."
	got, added, _ := Refine(body, Proposal{Need: "N2.", Steps: "S2.", Validation: "V2.", Scope: "X2."}, "product-owner")
	if got != body || added != nil {
		t.Errorf("Refine = %q, %v; want the body as it is, nothing added", got, added)
	}
}

// One Scope: given a person's Scope already on the issue under a bold
// label, when the product owner has its own guess, then its lines go at the
// end of that Scope, marked `Guessed:`, and no second Scope heading is written.
func TestGuessAddedToThePersonsBoldScope(t *testing.T) {
	guess := "Guessed: `src/b.go`."
	for name, body := range map[string]string{
		"before a heading": "## Need\n\nN.\n\n## Validation\n\nV.\n\n---\n\n**Scope:** `src/a.go`\n\nMore of theirs.\n\n## Verification\n\nC.",
		"before a break":   "## Need\n\nN.\n\n## Validation\n\nV.\n\n**Scope**\n\n`src/a.go`\n\nMore of theirs.\n\n---\n\n## Verification\n\nC.",
		"the last section": "## Need\n\nN.\n\n## Validation\n\nV.\n\n---\n\n**Scope**\n\n`src/a.go`\n\nMore of theirs.",
	} {
		got := insert(body, work.Scope, guess)
		if n := strings.Count(got, "Scope"); n != 1 {
			t.Errorf("%s: %d times Scope in %q; want the person's one", name, n, got)
		}
		if strings.Contains(got, "## Scope") {
			t.Errorf("%s: a second Scope heading was written: %q", name, got)
		}
		mine, theirs := strings.Index(got, guess), strings.LastIndex(got, "More of theirs.")
		if mine < 0 || theirs < 0 || mine < theirs {
			t.Errorf("%s: the guess is not after the person's lines: %q", name, got)
		}
		if next := strings.Index(got, "## Verification"); next >= 0 && mine > next {
			t.Errorf("%s: the guess is past the next heading: %q", name, got)
		}
		if b := strings.LastIndex(got, "---"); b > strings.Index(got, "**Scope") && mine > b {
			t.Errorf("%s: the guess is past the thematic break: %q", name, got)
		}
		if !strings.Contains(got, "`src/a.go`") {
			t.Errorf("%s: the person's line is gone: %q", name, got)
		}
	}
}
