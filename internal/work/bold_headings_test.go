package work

import (
	"strings"
	"testing"
)

// Who it hurts is the Need: given an issue whose first line is
// `**Who it hurts:** a person waiting …`, when it is read, then that is the
// Need, its text the line's words after the label.
func TestBoldWhoItHurtsIsTheNeed(t *testing.T) {
	for _, label := range []string{"**Who it hurts:**", "**Who it hurts**:"} {
		body := label + " a person waiting nine minutes for a push.\n\n**Steps to reproduce**\n\n1. Run `snapsync push`.\n\n## Validation\n\nAnn pushes."
		need, ok := ByMeaning(body)[Need]
		if !ok || !strings.Contains(need.Text, "a person waiting nine minutes for a push.") {
			t.Errorf("%s: the Need = %+v", label, need)
		}
		if strings.Contains(need.Text, "Steps to reproduce") || strings.Contains(need.Text, "Run `snapsync") {
			t.Errorf("%s: the Need holds the next section: %q", label, need.Text)
		}
	}
	if h, ok := Heading("**Who it hurts:** a person waiting"); !ok || MeaningOf(h) != Need {
		t.Errorf("Heading = %q, %v; want one that means the Need", h, ok)
	}
	if got := Headings.Of(Need); len(got) == 0 || got[0] != "Need" {
		t.Errorf("Of(Need) = %v; the role still writes Need first", got)
	}
}

// Bold Validation is read: given a line `**Validation**` or
// `**Validation:**` followed by Given / When / Then bullets, when it is read,
// then that is the Validation.
func TestBoldValidationIsRead(t *testing.T) {
	for _, label := range []string{"**Validation**", "**Validation:**", "**Validation**:"} {
		if h, ok := Heading(label); !ok || h != "Validation" {
			t.Errorf("Heading(%q) = %q, %v", label, h, ok)
		}
		body := "## Need\n\nA.\n\n" + label + "\n\n- **Scenario: it passes**\n  - Given a file\n  - When it runs\n  - Then it passes\n\n## Scope\n\nD."
		v, ok := ByMeaning(body)[Validation]
		if !ok || !strings.Contains(v.Text, "Then it passes") {
			t.Errorf("%s: the Validation = %+v", label, v)
		}
		if strings.Contains(v.Text, "D.") {
			t.Errorf("%s: the Validation holds the Scope: %q", label, v.Text)
		}
		if _, there := Sections(body)["Validation"]; !there {
			t.Errorf("%s: Sections has no Validation", label)
		}
	}
}

// Bold Steps, Expected, Actual kept: given `**Steps to reproduce**`,
// `**Expected:**` and `**Actual:**` labels, when it is read, then the Steps
// is a section, and Expected and Actual are its text, not headings.
func TestBoldStepsExpectedActual(t *testing.T) {
	if h, ok := Heading("**Steps to reproduce**"); !ok || h != "Steps to reproduce" {
		t.Errorf("Heading(Steps) = %q, %v", h, ok)
	}
	for _, l := range []string{"**Expected:** about 40 files.", "**Actual:** `node_modules` uploaded.", "**Expected:**", "**Note:** a word."} {
		if h, ok := Heading(l); ok {
			t.Errorf("Heading(%q) = %q; another bold label is no heading", l, h)
		}
	}
	body := "**Who it hurts:** Ann.\n\n**Steps to reproduce**\n\n1. Run it.\n\n**Expected:** about 40 files.\n\n**Actual:** 18412 files.\n\n**Validation:**\n\n- Given a\n- When b\n- Then c"
	steps := ByMeaning(body)[Steps].Text
	if !strings.Contains(steps, "1. Run it.") || !strings.Contains(steps, "**Expected:** about 40 files.") || !strings.Contains(steps, "**Actual:** 18412 files.") {
		t.Errorf("the Steps = %q; want Expected and Actual in its text", steps)
	}
	if strings.Contains(steps, "Then c") {
		t.Errorf("the Steps holds the Validation: %q", steps)
	}
}

// A bold word inside a sentence: given `**Validation**` in the middle of a
// paragraph, when it is read, then it is not taken as a section.
func TestBoldWordInASentenceIsNoSection(t *testing.T) {
	line := "We changed what the **Validation** says in the middle of a paragraph."
	if h, ok := Heading(line); ok {
		t.Errorf("Heading(%q) = %q", line, h)
	}
	body := "## Need\n\nA.\n\n" + line + "\n\n## Scope\n\nD."
	if _, ok := ByMeaning(body)[Validation]; ok {
		t.Error("a bold word inside a sentence is taken as the Validation")
	}
	if got := ByMeaning(body)[Need].Text; !strings.Contains(got, "**Validation**") {
		t.Errorf("the Need = %q; want the sentence kept in it", got)
	}
}
