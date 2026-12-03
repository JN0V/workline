package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/devmark"
)

// A person's edit on its description is kept apart, below the engine's
// part, and never rewritten by the next rounds (#2572).
func TestDescriptionKeepsAPersonsEditApart(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green, Passed: 4}
	a := devmark.Act{Act: "code", Issue: 3, Proof: green}
	first := describe(a, true, Subjects{}, atHead{Round: 1, Pushed: true}, nil...)
	a = a.Written(withPerson(first, a, ""))
	if a.Wrote != first {
		t.Fatalf("the record does not keep the description written:\n%s", a.Wrote)
	}

	// Unchanged on the forge, its line ends a web editor's: no person's part.
	if got := withPerson(first, a, strings.ReplaceAll(first, "\n", "\r\n")); got != first {
		t.Errorf("an unchanged description gets a person's part:\n%s", got)
	}

	// A person adds a line below: kept under its heading, the engine's part
	// rewritten at the next head.
	live := first + "\nPlease also check the GitLab side by hand.\n"
	a.Proof = &devmark.Proof{Result: devmark.Red, Passed: 3, Red: []string{"T.new"}}
	second := withPerson(describe(a, false, Subjects{}, atHead{Round: 2, Pushed: true}, nil...), a, live)
	engine, person := splitPerson(second)
	if person != "Please also check the GitLab side by hand." {
		t.Errorf("the person's text is not kept apart as they wrote it: %q\n%s", person, second)
	}
	if !strings.Contains(engine, "T.new") || strings.Contains(engine, "Please also check") {
		t.Errorf("the engine's part is not the new head's alone:\n%s", engine)
	}
	if !strings.Contains(second, "\n## "+FromPersonHeading+"\n") {
		t.Errorf("no `## %s` heading:\n%s", FromPersonHeading, second)
	}

	// The next round, the description as it left it: the person's part
	// kept once, not doubled.
	a = a.Written(second)
	a.Proof = green
	third := withPerson(describe(a, true, Subjects{}, atHead{Round: 3, Pushed: true}, nil...), a, second)
	if _, p := splitPerson(third); p != person || strings.Count(third, "## "+FromPersonHeading) != 1 {
		t.Errorf("the person's part is not kept as it was, once:\n%s", third)
	}

	// A person edits the engine's part itself: the whole of it kept, as
	// they left it.
	edited := strings.Replace(second, "Closes #3", "Closes #3 (and #4, by hand)", 1)
	if _, p := splitPerson(withPerson(first, a, edited)); p != strings.TrimSpace(edited) {
		t.Errorf("a person's edit of the engine's part is lost: %q", p)
	}
}

// A record from before its description was kept: the engine's own
// description is rewritten, a person's kept apart.
func TestDescriptionFromAnOlderRecord(t *testing.T) {
	a := devmark.Act{Act: "code", Issue: 3}
	old := "Closes #3\n\nThe developer's code for #3, **a Draft**: not proven green.\n\n## Tried\n\n- Not tried: the commands the issue names to verify it.\n"
	if p := personPart(a, old); p != "" {
		t.Errorf("the engine's own older description is read as a person's: %q", p)
	}
	if p := personPart(a, "My own words on it."); p != "My own words on it." {
		t.Errorf("a person's description is not kept: %q", p)
	}
}

// Marked ready, its description says so: no Draft, every check green, a
// person's part kept (#2572); a record keeping none rewrites nothing.
func TestReadyDescriptionSaysReady(t *testing.T) {
	a := devmark.Act{Act: "code", Issue: 3, Proof: &devmark.Proof{Result: devmark.Red, Red: []string{"T.env"}}}
	if got := readyDescription(a, "anything", "abcdef1234"); got != "" {
		t.Errorf("a record keeping no description rewrites one:\n%s", got)
	}
	opened := describe(a, false, Subjects{}, atHead{Draft: true}, nil...)
	a = a.Written(opened)
	got := readyDescription(a, opened+"\nA person's line.\n", "abcdef1234")
	engine, person := splitPerson(got)
	if strings.Contains(engine, "**a Draft**") || strings.Contains(engine, draftLine+"yes") {
		t.Errorf("the ready description still says a Draft:\n%s", got)
	}
	if !strings.Contains(engine, draftLine+"no") || !strings.Contains(engine, checksLine+"every one green at abcdef1") {
		t.Errorf("the ready description does not say its state and checks:\n%s", got)
	}
	if person != "A person's line." {
		t.Errorf("the person's part is not kept: %q", person)
	}
	// Its round records the ready description (review.go's pre): the next
	// round reads only the person's line as theirs, not the engine's part.
	if p := personPart(a.Written(got), got); p != "A person's line." {
		t.Errorf("the next round reads the ready description as a person's: %q", p)
	}
}

// Its agent's notes and closing words that report a try are under
// `## Tried`; the others not.
func TestTriesReadFromItsWords(t *testing.T) {
	got := tries("Renamed a helper.", "Done.\n\nTried: ran `make probe` on a clone; it printed 3.\n\nNothing else.", "- Ran the CLI by hand.")
	if len(got) != 2 || !strings.Contains(got[0], "make probe") || !strings.Contains(got[1], "Ran the CLI") {
		t.Errorf("tries = %q", got)
	}
}
