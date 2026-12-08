package work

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
