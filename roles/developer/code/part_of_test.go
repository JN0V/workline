package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/devmark"
)

// unreadWords are closing words as the developer keeps them unread.
func unreadWords(w string) string {
	return "Its agent's closing words as they came, read as no YAML: nothing of them applied.\n\n~~~\n" + w + "\n~~~\n"
}

// On an issue with Validation scenarios, its agent's words keep it open
// only by a scenario of the issue they name, or a try they say not run
// that no open `For a person:` issue they name holds (#2645).
func TestPartOfOnlyForAScenarioOrATryLeft(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green}
	h := atHead{Scenarios: []string{"Two by three", "By zero"}, ForPerson: []int{12}}
	open := func(b string) bool {
		return strings.HasPrefix(b, "Part of #3\n\n## "+LeftHeading) && !strings.Contains(b, "Closes #3")
	}
	for name, c := range map[string]struct {
		said, unread string
		opens        bool
		holds, lacks []string
	}{
		"a scenario named": {unread: "Not done: by zero, not built yet.", opens: true,
			holds: []string{"- The Validation scenario not met, as its agent names it: **By zero**."}, lacks: []string{"**Two by three**"}},
		"a scenario named in its note": {said: "Its agent's note, as posted on the issue:\n\nNot done: Two by three.", opens: true,
			holds: []string{"**Two by three**"}},
		"no scenario named": {unread: "Not done: the CI step, only a person changes it.",
			holds: []string{"Closes #3", "## Its agent's words, unread", "Not done: the CI step"}},
		"a note naming none": {said: "Its agent's note, as posted on the issue:\n\nNot done: the manual try.",
			holds: []string{"Closes #3", "## " + NotedHeading, "Not done: the manual try."}},
		"a try not run": {unread: "Not tried: the try on a trial copy, none here.", opens: true,
			holds: []string{"- A try its agent could not run", "## Tried", "- Not run by its agent, as it says why:\n  - Not tried: the try on a trial copy, none here.\n"}},
		"a try held by a For a person issue": {unread: "Not tried: the try on a trial copy, none here; #12 holds it.",
			holds: []string{"Closes #3", "  - Not tried: the try on a trial copy, none here; #12 holds it. (held by a `For a person:` issue it names)\n"}},
		"a try naming another issue": {unread: "Not tried: the try on a trial copy; see #13.", opens: true},
	} {
		a := devmark.Act{Issue: 3, Proof: green}
		if c.unread != "" {
			a.Unread = []string{unreadWords(c.unread)}
		}
		var said []string
		if c.said != "" {
			said = []string{c.said}
		}
		hh := h
		hh.Draft = false
		b := describe(a, true, Subjects{}, hh, said...)
		if open(b) != c.opens {
			t.Errorf("%s: part of %v, want %v:\n%s", name, open(b), c.opens, b)
		}
		for _, w := range c.holds {
			if !strings.Contains(b, w) {
				t.Errorf("%s: no %q in:\n%s", name, w, b)
			}
		}
		for _, w := range c.lacks {
			if strings.Contains(b, w) {
				t.Errorf("%s: %q in:\n%s", name, w, b)
			}
		}
	}
}

// A file the change needed, refused, keeps it open whatever its
// scenarios (#2645).
func TestPartOfForARefusedFile(t *testing.T) {
	a := devmark.Act{Issue: 3, Proof: &devmark.Proof{Result: devmark.Green}, Refused: []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file"}}}
	b := describe(a, true, Subjects{}, atHead{Scenarios: []string{"By zero"}})
	if !strings.HasPrefix(b, "Part of #3\n\n## "+LeftHeading) || !strings.Contains(b, "- `.github/workflows/ci.yml`: refused at apply") {
		t.Errorf("body: %s", b)
	}
}

// Only open issues titled `For a person:` hold a person's part.
func TestForPerson(t *testing.T) {
	got := forPerson(forgeIssues())
	if len(got) != 1 || got[0] != 12 {
		t.Errorf("for a person: %v", got)
	}
}

func forgeIssues() []forge.Issue {
	return []forge.Issue{{ID: 12, Title: "For a person: the trial copy's try"}, {ID: 13, Title: "Multiply"}, {ID: 14, Title: "For a person: done", Closed: true}}
}
