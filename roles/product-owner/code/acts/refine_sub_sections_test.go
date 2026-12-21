package acts

import (
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// scoped is an issue whose Scope holds two sub-sections of its own, the
// probe of #3199.
const scoped = "## Need\n\nA.\n\n## Scope\n\nintro line\n\n### Decided by the person\n\nP.\n\n### Code touched\n\n`x.go`\n\n## Notes\n\nN."

// Given a Scope holding two "###" sub-sections, When the role gives a new
// Scope, Then the issue holds the new text alone under it, and the next
// "##" section is untouched.
func TestScopeWithSubSectionsRewrittenWhole(t *testing.T) {
	scope := "intro line\n\n### Decided by the person\n\nP.\n\n### Owner's decision, changes to the above\n\nO."
	body, added, _ := Refine(scoped, record.Proposal{Scope: scope, Revise: []string{"Scope"}}, record.Keeper)
	want := "## Need\n\nA.\n\n---\n\n## Scope\n\n" + scope + "\n\n## Notes\n\nN."
	if body != want || len(added) != 1 {
		t.Errorf("Refine = %q, %v\nwant %q", body, added, want)
	}
}

// Given a Scope with sub-sections, When the role gives the same text
// again, Then nothing is written.
func TestScopeWithSubSectionsGivenAgain(t *testing.T) {
	scope := "intro line\n\n### Decided by the person\n\nP.\n\n### Code touched\n\n`x.go`"
	body, added, kept := Refine(scoped, record.Proposal{Scope: scope, Revise: []string{"Scope"}}, record.Keeper)
	if body != scoped || added != nil || len(kept) != 1 {
		t.Errorf("Refine = %q, %v, kept %v", body, added, kept)
	}
}

// Given an issue whose sections are all "###", When one is rewritten, Then
// it ends at the next "###".
func TestSectionRewrittenAtItsLevel(t *testing.T) {
	in := "### Need\n\nA.\n\n### Scope\n\n`x.go`\n\n### Notes\n\nN."
	body, _, _ := Refine(in, record.Proposal{Scope: "`y.go`", Revise: []string{"Scope"}}, record.Keeper)
	if want := "### Need\n\nA.\n\n---\n\n### Scope\n\n`y.go`\n\n### Notes\n\nN."; body != want {
		t.Errorf("Refine = %q\nwant %q", body, want)
	}
}
