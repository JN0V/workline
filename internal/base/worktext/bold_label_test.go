package worktext

import (
	"strings"
	"testing"
)

// A bold label on its own line is read as that section, as a person
// reads it: its heading the table's, the text after it its first line.
func TestBoldLabel(t *testing.T) {
	for _, c := range []struct {
		line, heading, rest string
		ok                  bool
	}{
		{"**Need:** a person needs it.", "Need", "a person needs it.", true},
		{"**Need**: a person needs it.", "Need", "a person needs it.", true},
		{"**Validation**", "Validation", "", true},
		{"**Scope:**", "Scope", "", true},
		{"**scope**", "Scope", "", true},
		{"__Steps to reproduce:__", "Steps to reproduce", "", true},
		{"**Need** of the users is plain.", "", "", false},
		{"- **Scenario: a claim**", "", "", false},
		{"**Scenario: a claim**", "", "", false},
		{"**Note:** read this.", "", "", false},
		{"## Need", "Need", "", true},
	} {
		h, rest, ok := Label(c.line)
		if h != c.heading || rest != c.rest || ok != c.ok {
			t.Errorf("Label(%q) = %q, %q, %v; want %q, %q, %v", c.line, h, rest, ok, c.heading, c.rest, c.ok)
		}
	}
}

// boldBody is an issue written by a person with bold labels, as on
// workline's own backlog.
const boldBody = "**Need:** a project's owner needs the documentalist to find the false claims a search shows.\n\n" +
	"**Example:** on 4 doc pages, 17 fixed, 4 missed.\n\n" +
	"**Validation**\n" +
	"- **Scenario: a claim only a search disproves**\n  Given a page claiming a feature, When it runs, Then the claim is fixed.\n" +
	"- **Scenario: each reading call is bounded**\n  Given a call, When it reads, Then it stops at 40 turns.\n\n" +
	"**Scope**\n- `roles/documentalist/code/read.go`\n"

func TestBoldLabelsReadAsSections(t *testing.T) {
	have := ByMeaning(boldBody)
	for _, m := range Required {
		if strings.TrimSpace(have[m].Text) == "" {
			t.Errorf("%s not read from the bold labels: %+v", m, have)
		}
	}
	if !strings.HasPrefix(have[Need].Text, "a project's owner needs") {
		t.Errorf("the Need's text on the label's line is lost: %q", have[Need].Text)
	}
	if !strings.Contains(have[Example].Text, "17 fixed") {
		t.Errorf("Example not read: %q", have[Example].Text)
	}
	if n := len(Scenarios(have[Validation].Text)); n != 2 {
		t.Errorf("the bold scenario bullets: %d read, want 2", n)
	}
}

// draftAndRewrite is a person's bold-label draft above the product
// owner's "##" rewrite, as on an issue the product owner refined: Need
// and Example are bold labels only.
const draftAndRewrite = "**Need:** an owner needs to see what a verifier would have kept.\n\n" +
	"**Example:** 23 to 26 points against 16 to 19.\n\n" +
	"**Validation**\n" +
	"- **Scenario: nobody waits for it**\n  - Given shadow\n  - When posted\n  - Then before\n" +
	"- **Scenario: a draft only scenario**\n  - Given x\n  - Then y\n\n" +
	"---\n\n" +
	"**Verification**\n- the draft's: a case for refusal, `none` and `cmd:`.\n\n" +
	"**Scope**\n- the draft's scope\n\n" +
	"## Validation\n\n" +
	"- **Never changes a review:** Given shadow, When it reviews, Then the same.\n" +
	"- **Nobody waits for it:** Given shadow, When posted, Then before.\n\n" +
	"---\n\n" +
	"## Verification\n\n- the tester's\n\n" +
	"## Scope\n\nLeft to the line only for the timeout case.\n"

// A "##" section wins over a bold label of its meaning; a bold label
// with no "##" section of its meaning is still read.
func TestSectionWinsOverBoldLabel(t *testing.T) {
	have := ByMeaning(draftAndRewrite)
	if !strings.HasPrefix(have[Need].Text, "an owner needs") || !strings.Contains(have[Example].Text, "23 to 26") {
		t.Errorf("the bold-only Need or Example is lost: %+v", have)
	}
	var names []string
	for _, s := range Scenarios(have[Validation].Text) {
		names = append(names, s.Name)
	}
	if want := []string{"Never changes a review", "Nobody waits for it"}; strings.Join(names, "|") != strings.Join(want, "|") {
		t.Errorf("scenarios %q, want the rewrite's %q", names, want)
	}
	for m, want := range map[Meaning]string{Verification: "- the tester's", Scope: "Left to the line only for the timeout case."} {
		if got := strings.TrimSpace(have[m].Text); got != want {
			t.Errorf("%s: %q, want %q", m, got, want)
		}
	}
	s := Sections(draftAndRewrite)
	if strings.Contains(s["Scope"], "the draft's") || !strings.Contains(s["Need"], "an owner needs") {
		t.Errorf("Sections: %q", s)
	}
}

// An empty "##" section, or a form's field left empty, wins over no bold
// label: the label's text is still read.
func TestEmptySectionKeepsBoldLabel(t *testing.T) {
	for _, empty := range []string{"## Scope\n\n", "### Scope\n\n" + NoResponse + "\n"} {
		body := "**Need:** a need.\n\n**Scope**\n- `lib.sh`\n\n" + empty
		if got := strings.TrimSpace(ByMeaning(body)[Scope].Text); got != "- `lib.sh`" {
			t.Errorf("%q: Scope %q, want the bold label's", empty, got)
		}
	}
}
