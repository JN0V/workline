package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/devmark"
)

// triedOf is the body's `## Tried` section, to its end: the last one.
func triedOf(t *testing.T, b string) string {
	t.Helper()
	_, after, ok := strings.Cut(b, "\n## Tried\n")
	if !ok {
		t.Fatalf("no ## Tried in the body: %s", b)
	}
	return after
}

// closing is its agent's closing words as the engine keeps them when
// nothing of them read as YAML: quoted, as they came.
func closing(words string) string {
	return "Its agent's closing words as they came, read as no YAML: nothing of them applied.\n\n~~~\n" + words + "\n~~~\n"
}

// Try run and told: Given an issue whose Verification asks one command run
// on a copy of the repository, When the developer builds it, Then it
// runs that command and writes the command, its output's key lines and the
// result under `## Tried`: the agent's `Tried:` note, no fixed "Not tried"
// line, and not left among its agent's words, unread.
func TestBodyTriedTellsTheTryRun(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green}
	note := "Tried: `workline route --ai none` on a copy of the fixture repository.\n" +
		"Output: `would take #7: no agent, nothing claimed`.\n" +
		"Result: exit 0, as the issue expects."
	b := body(devmark.Act{Issue: 7, Proof: green, Unread: []string{closing(note)}}, true)
	tried := triedOf(t, b)
	for _, want := range []string{"workline route --ai none", "would take #7: no agent, nothing claimed", "exit 0"} {
		if !strings.Contains(tried, want) {
			t.Errorf("## Tried lacks %q: %s", want, tried)
		}
	}
	if strings.Contains(strings.ToLower(b), "not tried") {
		t.Errorf("the fixed Not tried line stays: %s", b)
	}
	if strings.Contains(b, "## Its agent's words, unread") {
		t.Errorf("the Tried note is left among its agent's words, unread: %s", b)
	}
}

// Try it cannot run: Given a try that needs a forge run or a device, When
// the developer builds it, Then `## Tried` says which try was not run and
// why, one line each, and names the linked `For a person:` issue.
func TestBodyTriedNamesATryNotRun(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green}
	note := "Tried:\n" +
		"- Not run: the workflow `release.yml` on the forge, it needs a forge run.\n" +
		"- Not run: the flash of the board, it needs a device. For a person: #2645."
	b := body(devmark.Act{Issue: 7, Proof: green, Unread: []string{closing(note)}}, true)
	tried := triedOf(t, b)
	for _, want := range []string{
		"the workflow `release.yml` on the forge", "it needs a forge run",
		"the flash of the board", "it needs a device", "#2645",
	} {
		if !strings.Contains(tried, want) {
			t.Errorf("## Tried lacks %q: %s", want, tried)
		}
	}
	for _, line := range []string{"the workflow `release.yml` on the forge", "the flash of the board"} {
		n := 0
		for _, l := range strings.Split(tried, "\n") {
			if strings.Contains(l, line) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the try %q is on %d lines of ## Tried, want one: %s", line, n, tried)
		}
	}
	if strings.Contains(strings.ToLower(b), "not tried") {
		t.Errorf("the fixed Not tried line stays: %s", b)
	}
}

// No try asked: Given a Verification with tests only, When the pull request
// opens, Then `## Tried` says the tests ran, as today.
func TestBodyTriedSaysTheTestsRan(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green}
	tried := triedOf(t, body(devmark.Act{Issue: 7, Proof: green}, true))
	if !strings.Contains(tried, "the project's tests") {
		t.Errorf("## Tried does not say the tests ran: %s", tried)
	}
}

// No fixed line: Given any pull request, When it opens, Then its `## Tried`
// holds no 'Not tried' line written the same for every issue.
func TestBodyTriedHoldsNoFixedNotTried(t *testing.T) {
	green := &devmark.Proof{Result: devmark.Green}
	for name, c := range map[string]struct {
		a     devmark.Act
		ready bool
	}{
		"tests only":  {devmark.Act{Issue: 3, Proof: green}, true},
		"a draft":     {devmark.Act{Issue: 3}, false},
		"part left":   {devmark.Act{Issue: 3, Proof: green, Unread: []string{closing("Not done: the CI step, only a person.")}}, true},
		"a try told":  {devmark.Act{Issue: 3, Proof: green, Unread: []string{closing("Tried: `go vet ./...`, no output, exit 0.")}}, true},
	} {
		b := body(c.a, c.ready)
		if tried := triedOf(t, b); strings.Contains(strings.ToLower(tried), "not tried") {
			t.Errorf("%s: a fixed Not tried line: %s", name, tried)
		}
	}
}
