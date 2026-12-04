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
		"a scenario named": {unread: "Not done: **By zero**, not built yet.", opens: true,
			holds: []string{"- The Validation scenario not met, as its agent names it: **By zero**."}, lacks: []string{"**Two by three**"}},
		"a scenario named in its note": {said: "Its agent's note, as posted on the issue:\n\nNot done: Two by three.", opens: true,
			holds: []string{"**Two by three**"}},
		"a scenario's words, not its name": {unread: "Not done: by zero; two by three is built.",
			holds: []string{"Closes #3", "Not done: by zero"}},
		"no scenario named": {unread: "Not done: the CI step, only a person changes it.",
			holds: []string{"Closes #3", "## Its agent's words, unread", "Not done: the CI step"}},
		"a note naming none": {said: "Its agent's note, as posted on the issue:\n\nNot done: the CI step, only a person changes it.",
			holds: []string{"Closes #3", "## " + NotedHeading, "Not done: the CI step"}},
		"a note of a try left": {said: "Its agent's note, as posted on the issue:\n\nNot done: the manual try.", opens: true,
			holds: []string{"- A try its agent could not run", "  - Not done: the manual try.\n"}, lacks: []string{"## " + NotedHeading}},
		"a try not run, in #2612's words": {unread: "Not done: the Verification's manual try on a clone of the trial copy (`workline run`) was not run.", opens: true,
			holds: []string{"- A try its agent could not run", "- Not run by its agent, as it says why:\n  - Not done: the Verification's manual try on a clone of the trial copy"}},
		"a try not run, whatever its opening": {unread: "The try on a trial copy could not be run here.", opens: true,
			holds: []string{"  - The try on a trial copy could not be run here.\n"}},
		"a try in Not done words, held": {unread: "Not done: the manual try was not run; #12 holds it.",
			holds: []string{"Closes #3", "(held by a linked `For a person:` issue it names)"}},
		"a try not run": {unread: "Not tried: the try on a trial copy, none here.", opens: true,
			holds: []string{"- A try its agent could not run", "## Tried", "- Not run by its agent, as it says why:\n  - Not tried: the try on a trial copy, none here.\n"}},
		"a try held by a For a person issue": {unread: "Not tried: the try on a trial copy, none here; #12 holds it.",
			holds: []string{"Closes #3", "  - Not tried: the try on a trial copy, none here; #12 holds it. (held by a linked `For a person:` issue it names)\n"}},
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

// A short scenario name is named only whole, as the issue writes it:
// a word holding it, or its words in another case, name it not (#2645).
func TestNamesScenarioWhole(t *testing.T) {
	for p, want := range map[string]bool{
		"Not done: **Empty**, not built.":     true,
		"Not done: Empty, not built.":         true,
		"Not done: the Empty-list check.":     true,
		"Not done: the cache is not emptied.": false,
		"Not done: Emptying the cache.":       false,
		"Not done: an empty list, not built.": false,
		"Not done: the \"Empty\" scenario.":   true,
	} {
		if got := namesScenario(p, "Empty"); got != want {
			t.Errorf("%q names Empty: %v, want %v", p, got, want)
		}
	}
}

// Only open issues titled `For a person:`, linked to the issue, hold a
// person's part of it (#2645).
func TestForPerson(t *testing.T) {
	l := []forge.Issue{
		{ID: 12, Title: "For a person: the trial copy's try", Body: "The try of #3, on a trial copy."},
		{ID: 13, Title: "Multiply"},
		{ID: 14, Title: "For a person: done", Body: "Of #3.", Closed: true},
		{ID: 15, Title: "For a person: another issue's try", Body: "The try of #30."},
		{ID: 16, Title: "For a person: a sub-issue"},
		{ID: 17, Title: "For a person: named by the issue"},
	}
	got := forPerson(l, forge.Issue{ID: 3, Body: "Left: #17 holds the CI file.", Children: []int{16}})
	if len(got) != 3 || got[0] != 12 || got[1] != 16 || got[2] != 17 {
		t.Errorf("for a person: %v, want [12 16 17]", got)
	}
}
