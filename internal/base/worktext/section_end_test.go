package worktext

import (
	"strings"
	"testing"
)

// subSections is an issue whose Scope holds two sub-sections of its own.
const subSections = "## Need\n\nA.\n\n## Scope\n\nintro line\n\n### Decided by the person\n\nP.\n\n### Code touched\n\n`x.go`\n\n## Notes\n\nN."

// Given a Scope holding two "###" sub-sections, When a role reads it, Then
// its text holds both, and the next "##" section is its own.
func TestSectionReadWhole(t *testing.T) {
	got := Sections(subSections)
	want := "\nintro line\n\n### Decided by the person\n\nP.\n\n### Code touched\n\n`x.go`\n\n"
	if got["Scope"] != want {
		t.Errorf("Scope = %q\nwant %q", got["Scope"], want)
	}
	if got["Notes"] != "\nN.\n" {
		t.Errorf("Notes = %q", got["Notes"])
	}
	for _, h := range []string{"Decided by the person", "Code touched"} {
		if _, ok := got[h]; ok {
			t.Errorf("%s read as a section of its own", h)
		}
	}
}

// Given sections all "###", When one is read, Then it ends at the next
// "###"; a scenario heading stays in the section it lies in. A bold
// label, the deepest, ends at any heading.
func TestSectionEndsAtItsLevel(t *testing.T) {
	body := "### Need\n\nA.\n\n### Validation\n\n### Scenario: one\n\nGiven a.\n\n### Scope\n\n`x.go`\n\n## Notes\n\nN."
	got := Sections(body)
	if got["Validation"] != "\n### Scenario: one\n\nGiven a.\n\n" || got["Scope"] != "\n`x.go`\n\n" || got["Need"] != "\nA.\n\n" {
		t.Errorf("Sections = %q", got)
	}
	if got := Sections("**Need:** B.\n\n### Scope\n\n`y.go`"); got["Need"] != "B.\n\n" || got["Scope"] != "\n`y.go`\n" {
		t.Errorf("a bold label: Sections = %q", got)
	}
	lines := strings.Split(body, "\n")
	if end := End(lines, 0); lines[end] != "### Validation" {
		t.Errorf("End(Need) = %d, %q", end, lines[end])
	}
}
