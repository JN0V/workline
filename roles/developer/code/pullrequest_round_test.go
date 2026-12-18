package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
	"go.yaml.in/yaml/v3"
)

// roundDescription runs a review round whose agent proposes patches and
// closing notes, from a record with no refusals and no proof, and gives
// the description the round writes for its pull request (the `body` of
// out/merge-request.yaml, as the opening writes it) and the text of the
// record comment it keeps.
func roundDescription(t *testing.T, patches []intent.Intention, notes ...string) (body, record string) {
	t.Helper()
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(roundFile, round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: devmark.Act{Act: "code", Issue: 3}.Written("Closes #3\n"),
		Asked: []devmark.Asked{{Key: "correctness|src/lib.go|wrong", Lens: "correctness", Where: "src/lib.go:1", Holds: "blocks", Text: "wrong"}}})
	writeJSON(boundsFile, Bounds{Issue: 3, Scope: []string{"src/lib.go"}})
	intents := append([]intent.Intention{}, patches...)
	for _, n := range notes {
		intents = append(intents, intent.Intention{Kind: "note", Value: n})
	}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		t.Fatal(err)
	}
	if code := reviewPost(runDir, repo, Settings{Rounds: 3}); code != 0 {
		t.Fatalf("reviewPost exited %d", code)
	}
	data, err := os.ReadFile(filepath.Join(runDir, "out", "merge-request.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var mr struct {
		Body string `yaml:"body"`
	}
	if err := yaml.Unmarshal(data, &mr); err != nil {
		t.Fatal(err)
	}
	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range out {
		if m, ok := in.Value.(map[string]any); ok && in.Kind == "comment" && m["sticky"] == devmark.RecordKey {
			record, _ = m["body"].(string)
		}
	}
	return mr.Body, record
}

// triedPart is what a description says under its `## Tried` heading.
func triedPart(t *testing.T, body string) string {
	t.Helper()
	_, after, ok := strings.Cut(body, "## Tried")
	if !ok {
		t.Fatalf("the description has no `## Tried` part:\n%s", body)
	}
	return after
}

// Rewritten each round
// Given a developer round that pushes a new head,
// When the round ends,
// Then the pull request's description states that head's checks, its
// Draft state, and what was tried and not tried at it.
func TestRoundRewritesTheDescriptionAtItsHead(t *testing.T) {
	// A round whose fix leaves a test red of its own: a Draft, the red named.
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.own"}, Exit: "exit status 1"},
		contract.TestOutcome{Passed: []string{"T.ok", "T.own"}}, nil)
	red, _ := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}})
	if strings.TrimSpace(red) == "" {
		t.Fatal("a round that pushes writes no description for its pull request")
	}
	redTried := triedPart(t, red)
	if !strings.Contains(redTried, "T.own") {
		t.Errorf("the head's red check is not under ## Tried:\n%s", red)
	}
	if !strings.Contains(redTried, "Draft") {
		t.Errorf("the head's Draft state is not under ## Tried:\n%s", red)
	}
	if !strings.Contains(redTried, "Not tried") && !strings.Contains(strings.ToLower(redTried), "not tried") {
		t.Errorf("what was not tried at the head is not under ## Tried:\n%s", red)
	}

	// The same round with its tests green: the description says that head's
	// own checks, not the first round's, and is no Draft.
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}},
		contract.TestOutcome{Passed: []string{"T.ok"}}, nil)
	green, _ := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}})
	if strings.TrimSpace(green) == "" {
		t.Fatal("a green round that pushes writes no description for its pull request")
	}
	greenTried := triedPart(t, green)
	if strings.Contains(greenTried, "T.own") {
		t.Errorf("the green head's ## Tried still names the red check of another head:\n%s", green)
	}
	if !strings.Contains(strings.ToLower(greenTried), "passed") {
		t.Errorf("the green head's checks are not said under ## Tried:\n%s", green)
	}
	if strings.Contains(green, "**a Draft**") {
		t.Errorf("a green head's description says it is a Draft:\n%s", green)
	}
	if greenTried == redTried {
		t.Errorf("two heads, one ## Tried: it is not written from the round's head")
	}
}

// The try kept
// Given an agent that lists a try in its TriedFile, and says another in
// prose,
// When the description is written,
// Then the listed try is under `## Tried` as it wrote it; its prose is
// never read for one (the audit's B4).
func TestTryListedIsUnderTried(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}},
		contract.TestOutcome{Passed: []string{"T.ok"}}, nil)
	list := intent.Intention{Kind: "patch", Value: map[string]any{"file": TriedFile, "content": "- ran `go run ./cmd/probe --check` by hand: it printed 3 lines\n"}}
	const prose = "Tried: renamed the helper `mulAll` in src/lib.go."
	body, _ := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}, list}, prose)
	if strings.TrimSpace(body) == "" {
		t.Fatal("a round that pushes writes no description for its pull request")
	}
	tried := triedPart(t, body)
	if !strings.Contains(tried, "go run ./cmd/probe --check") {
		t.Errorf("the try the agent listed is not under ## Tried:\n%s", body)
	}
	if strings.Contains(tried, "renamed the helper") {
		t.Errorf("a try read out of prose is under ## Tried:\n%s", tried)
	}
}

// Closes or Part of
// Given a round that ends,
// When the description is written,
// Then it says `Closes` or `Part of`, and what is left.
func TestRoundDescriptionClosesOrSaysPartOf(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}},
		contract.TestOutcome{Passed: []string{"T.ok"}}, nil)

	// Nothing left, nothing refused: it closes the issue.
	closes, _ := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}})
	if !strings.HasPrefix(closes, "Closes #3\n") {
		t.Errorf("a round that leaves nothing opens its description with %q, want `Closes #3`", firstLine(closes))
	}

	// The round's own patch touches a CI file only a person changes,
	// refused at apply, the record before the round having no refusal:
	// the description says Part of, and names what is left.
	ci := intent.Intention{Kind: "patch", Value: map[string]any{"file": ".github/workflows/ci.yml", "content": "name: ci\n"}}
	part, _ := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}, ci})
	if !strings.HasPrefix(part, "Part of #3") {
		t.Fatalf("a round leaving a refused file opens its description with %q, want `Part of #3`:\n%s", firstLine(part), part)
	}
	if !strings.Contains(part, "## "+LeftHeading) || !strings.Contains(part, ".github/workflows/ci.yml") {
		t.Errorf("the description does not say what is left, the refused CI file:\n%s", part)
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// A person's edits kept (the engine's half)
// Given a round that writes the description,
// When its record comment is kept,
// Then the record holds the body the engine wrote, which the next round
// compares with the live description to find a person's edit.
func TestRoundRecordKeepsTheBodyItWrote(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}},
		contract.TestOutcome{Passed: []string{"T.ok"}}, nil)
	body, record := roundDescription(t, []intent.Intention{{Kind: "patch", Value: libDiff}})
	if strings.TrimSpace(body) == "" {
		t.Fatal("a round that pushes writes no description for its pull request")
	}
	if record == "" {
		t.Fatal("the round keeps no record comment")
	}
	if !strings.Contains(record, "## Tried") {
		t.Errorf("the record does not keep the last body the engine wrote (its ## Tried part is not in it):\n%s", record)
	}
}
