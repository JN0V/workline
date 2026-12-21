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

// Given a "## " heading the table does not name above "### " headings it
// does, When a role reads the body, Then each of these is a section of its
// own, as is a bold label below a "## " section; a table's new name too.
func TestNamedHeadingEndsAnySection(t *testing.T) {
	got := Sections("## Bug\n\nIt breaks.\n\n### Steps to reproduce\n\n1. run\n\n### Validation\n\n- Given a.")
	if got["Bug"] != "\nIt breaks.\n\n" || got["Steps to reproduce"] != "\n1. run\n\n" || got["Validation"] != "\n- Given a.\n" {
		t.Errorf("Sections = %q", got)
	}
	got = Sections("## Scope\n\n`new.go`\n\n**Validation:** Given a, When b, Then c.")
	if got["Scope"] != "\n`new.go`\n\n" || got["Validation"] != "Given a, When b, Then c.\n" {
		t.Errorf("a bold label below: Sections = %q", got)
	}
	tb := Headings.With(Validation, "Accepted when")
	read := tb.Read("## Need\n\nA.\n\n### Accepted when\n\n- Given a.")
	if read[Need].Text != "\nA.\n\n" || read[Validation].Text != "\n- Given a.\n" {
		t.Errorf("a new name: Read = %+v", read)
	}
}
