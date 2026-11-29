package developer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/devmark"
)

// TestTaskTextNamesTheCodeNotPastes: the issue's question names its
// Scope, the frozen tests' paths, the test command and the bounds, and
// holds no code: its agent reads it in its worktree (ADR-0056, step 5).
func TestTaskTextNamesTheCodeNotPastes(t *testing.T) {
	b := Bounds{Issue: 5, Scope: []string{"lib.sh", "calc"}, Frozen: map[string]int{"tests/test_sub.sh": 5, "tests/other.sh": 4}}
	task := taskText(forge.Issue{ID: 5, Title: "Sub", Body: "## Need\n\nSubtract."}, nil, b, "sh run-tests.sh {report}", nil, Settings{MaxTurns: 40, MaxSeconds: 900})
	for _, want := range []string{"# Issue #5: Sub", "Subtract.", "- `lib.sh`", "- `calc`", "- `tests/test_sub.sh`",
		"`sh run-tests.sh {report}`", "40 turns at most", "900 seconds at most", "Edit the files in your worktree"} {
		if !strings.Contains(task, want) {
			t.Errorf("the question lacks %q:\n%s", want, task)
		}
	}
	for _, not := range []string{"tests/other.sh", "### `", "as it reads", "Patches"} {
		if strings.Contains(task, not) {
			t.Errorf("the question holds %q:\n%s", not, task)
		}
	}
	if none := taskText(forge.Issue{ID: 5}, nil, b, "", nil, Settings{}); !strings.Contains(none, "sets no test command") || strings.Contains(none, "turns at most") {
		t.Errorf("no test command nor caps, not said so:\n%s", none)
	}
}

// TestTaskTextSaysTestCommandUnread: tester settings it cannot read are
// said so, with why, never "the project sets no test command": the agent
// would not run tests the project has.
func TestTaskTextSaysTestCommandUnread(t *testing.T) {
	unread := errors.New("the tester's settings: json: cannot unmarshal number into Go struct field Settings.test-command of type string")
	task := taskText(forge.Issue{ID: 5}, nil, Bounds{Issue: 5, Scope: []string{"lib.sh"}}, "", unread, Settings{})
	if !strings.Contains(task, "could not be read: "+unread.Error()) || strings.Contains(task, "sets no test command") {
		t.Errorf("an unread test command not said so:\n%s", task)
	}
}

// TestTaskTextShowsTheObjectionAsYAML: the objection's form is shown whole,
// a YAML item, in its own file, when the tester froze a test (measured:
// written in the closing words, around prose, it was lost, #746).
func TestTaskTextShowsTheObjectionAsYAML(t *testing.T) {
	b := Bounds{Issue: 5, Scope: []string{"lib.sh"}, Frozen: map[string]int{"tests/test_sub.sh": 5}}
	task := taskText(forge.Issue{ID: 5, Title: "Sub"}, nil, b, "", nil, Settings{})
	for _, want := range []string{"```yaml\n- test: <file>\n  line: <n>", "the file `.workline/objections.yaml`", "- `tests/test_sub.sh`"} {
		if !strings.Contains(task, want) {
			t.Errorf("the question lacks %q:\n%s", want, task)
		}
	}
	if strings.Contains(taskText(forge.Issue{ID: 5}, nil, Bounds{Issue: 5, Scope: []string{"lib.sh"}}, "", nil, Settings{}), "objections.yaml") {
		t.Errorf("an objection form shown with no frozen test")
	}
}

// TestRoundTaskNamesTheCodeNotPastes: the review round's question names
// the findings, the Scope, the frozen tests and the test command, as an
// issue run's does, and asks a note a finding: its agent reads its branch
// in its worktree (ADR-0056, step 6).
func TestRoundTaskNamesTheCodeNotPastes(t *testing.T) {
	b := Bounds{Issue: 5, Scope: []string{"lib.sh"}, Frozen: map[string]int{"tests/test_sub.sh": 5}}
	r := round{MR: 9, Asked: []devmark.Asked{{Lens: "correctness", Where: "lib.sh:1", Text: "Important: sub swaps its operands", Holds: "blocks"}}}
	task := roundTask(r, forge.Issue{ID: 5, Title: "Sub"}, b, Settings{Rounds: 3, MaxTurns: 40}, "sh run-tests.sh {report}", nil)
	for _, want := range []string{"# Review round 1, 1 of 3 on a blocking finding, on your pull request 9", "sub swaps its operands", "# Issue #5: Sub", "- `lib.sh`",
		"- `tests/test_sub.sh`", "`sh run-tests.sh {report}`", "40 turns at most", "Edit the files in your worktree", "Its diff is your fix", "a `note` a finding"} {
		if !strings.Contains(task, want) {
			t.Errorf("the round's question lacks %q:\n%s", want, task)
		}
	}
	if strings.Contains(task, "Its diff is your code") || strings.Contains(task, "Patches") {
		t.Errorf("the round's question asks an issue run's answer, or patches:\n%s", task)
	}
}

// The owner's latest words: given a person of the project commented on
// the issue after it was written to ask one more thing, the developer's
// question carries that comment, with who wrote it and the rule that it
// is done or named in `Not done:`; an outsider's, a bot's, the engine's
// and a bare "+1" stay out.
func TestQuestionCarriesThePeoplesLatestComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	data := `{"issues": [{"id": 9, "title": "Multiply", "body": "## Need\n\nmul.", "labels": ["workline:ready"], "author": "ann", "insider": true,
	  "comments": [
	    {"body": "Please also add the modulo, mod a b.", "author": "bob"},
	    {"body": "One more thing: add div a b too, with its test.", "author": "ann", "insider": true, "created": "2026-01-02T09:00:00Z"},
	    {"body": "Ready for the developer.", "author": "workline-bot", "insider": true, "bot": true},
	    {"body": "<!-- workline:claim -->\nClaimed.", "author": "ann", "insider": true},
	    {"body": "+1", "author": "cy", "insider": true}
	  ]}], "merge-requests": []}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	asked, err := personsSaid(&forge.Fake{Path: path}, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0].Author != "ann" {
		t.Fatalf("the people's comments read %+v, want ann's alone", asked)
	}
	b := Bounds{Issue: 9, Scope: []string{"lib.sh"}}
	task := taskText(forge.Issue{ID: 9, Title: "Multiply", Body: "## Need\n\nmul."}, asked, b, "", nil, Settings{})
	for _, want := range []string{"## The latest comments of the project's people on the issue",
		"each thing they ask is done, or named in `Not done:`", "- A person of the project, @ann, 2026-01-02T09:00:00Z:",
		"  > One more thing: add div a b too, with its test."} {
		if !strings.Contains(task, want) {
			t.Errorf("the question lacks %q:\n%s", want, task)
		}
	}
	for _, not := range []string{"modulo", "Ready for the developer", "Claimed.", "+1"} {
		if strings.Contains(task, not) {
			t.Errorf("the question holds %q:\n%s", not, task)
		}
	}
	if strings.Index(task, "div a b") > strings.Index(task, "## What you may change") {
		t.Errorf("the comments come after the bounds, not with the issue:\n%s", task)
	}
}

// Nothing changes without a later comment: an issue with none, its
// question and closing words as before, no section of comments.
func TestQuestionWithoutCommentsIsAsBefore(t *testing.T) {
	b := Bounds{Issue: 9, Scope: []string{"lib.sh"}}
	is := forge.Issue{ID: 9, Title: "Multiply", Body: "## Need\n\nmul."}
	task := taskText(is, nil, b, "", nil, Settings{})
	if strings.Contains(task, "latest comments") {
		t.Errorf("a question with no comment holds a section of them:\n%s", task)
	}
	if !strings.HasPrefix(task, "# Issue #9: Multiply\n\n## Need\n\nmul.\n\n## What you may change\n\n") {
		t.Errorf("the question no longer opens on the issue then its bounds:\n%s", task)
	}
	if task != taskText(is, []forge.Note{}, b, "", nil, Settings{}) {
		t.Error("no comment and an empty list ask differently")
	}
}
