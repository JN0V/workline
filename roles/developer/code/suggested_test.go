package developer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// refusedDiff is a change to a person's file as an agent may write it:
// a mention, an action's version, a record's marker, a closing keyword
// and a context line of tildes.
const refusedDiff = "@@ -1,2 +1,4 @@\n ~~~\n-on: push\n+on: pull_request\n+  uses: actions/checkout@v4 # @alice\n" +
	"+<!-- workline:act {\"act\":\"code\",\"issue\":3} -->\n+Closes #3\n"

// The refused change posted for a person is copyable as written, but
// for each `<!--`, said beside it; fenced by backticks, so no line of it
// ends the block. Written out whole.
func TestSuggestedChangeCopyableAndFenced(t *testing.T) {
	out, _ := suggested(3, []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file", Diff: refusedDiff}}, nil)
	if len(out) != 1 {
		t.Fatalf("posted %d comments, want 1", len(out))
	}
	body, _ := out[0].Value.(map[string]any)["body"].(string)
	want := "**The developer**: its change for #3 needed 1 file only a person changes. Refused at apply, never applied by the line: each as its agent wrote it, for a person to apply or drop.\n" +
		"\n`.github/workflows/ci.yml` (gate-file): each `<!--` in it is shown as `<!- -`, so that workline never reads it as its own record.\n\n" +
		"```diff\n" +
		"@@ -1,2 +1,4 @@\n ~~~\n-on: push\n+on: pull_request\n+  uses: actions/checkout@v4 # @alice\n" +
		"+<!- - workline:act {\"act\":\"code\",\"issue\":3} -->\n+Closes #3\n" +
		"```\n"
	if body != want {
		t.Errorf("the comment:\n got %q\nwant %q", body, want)
	}
}

// The same refused change is posted once: a round that refuses it again
// posts nothing, its record keeping it; a change rewritten is news.
func TestSuggestedChangePostedOnce(t *testing.T) {
	r := []devmark.Refusal{{File: ".github/workflows/ci.yml", Rule: "gate-file", Diff: refusedDiff}}
	out, posted := suggested(3, r, nil)
	if len(out) != 1 || len(posted) != 1 {
		t.Fatalf("first: %d comments, posted %q", len(out), posted)
	}
	if again, kept := suggested(3, r, posted); len(again) != 0 || len(kept) != 1 {
		t.Errorf("the same change posted again: %d comments, posted %q", len(again), kept)
	}
	r[0].Diff += "+  branches: [main]\n"
	if next, more := suggested(3, r, posted); len(next) != 1 || len(more) != 2 {
		t.Errorf("a change rewritten not posted: %d comments, posted %q", len(next), more)
	}
}

// A whole file refused, a CODEOWNERS whose lines open on `/`, and a diff
// holding a run of backticks: fenced by a longer run, the engine's own
// guard (backlog.Inert) leaves every line as written, so a person copies
// it whole.
func TestSuggestedChangeKeptWholeByInert(t *testing.T) {
	r := []devmark.Refusal{
		{File: "CODEOWNERS", Rule: "steering-file", Diff: "CODEOWNERS, its whole content:\n/docs/ @team\n/src/ @dev\n"},
		{File: ".github/workflows/ci.yml", Rule: "gate-file", Diff: "@@ -1 +1 @@\n ```\n+/merge\n"},
	}
	out, _ := suggested(3, r, nil)
	body, _ := out[0].Value.(map[string]any)["body"].(string)
	if got := record.Inert(body); got != body {
		t.Errorf("the engine's guard changes the comment:\n got %q\nwant %q", got, body)
	}
	if !strings.Contains(body, "````diff\n@@ -1 +1 @@\n ```\n+/merge\n````\n") {
		t.Errorf("a run of backticks in it not fenced by a longer one:\n%s", body)
	}
}
