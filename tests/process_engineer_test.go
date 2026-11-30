package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/role"
)

// processEngineer loads the shipped role roles/process-engineer, as the
// line does, and fails the test when it does not load.
func processEngineer(t *testing.T) *role.Role {
	t.Helper()
	r, err := role.Load(filepath.Join("..", "roles"), "process-engineer")
	if err != nil {
		t.Fatalf("the process engineer does not load: %v", err)
	}
	return r
}

// engineerWords is the role's instruction, lower-cased, on one line: what
// the agent is told to do.
func engineerWords(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "roles", "process-engineer", "prompts", "instruction.md"))
	if err != nil {
		t.Fatalf("the process engineer has no instruction in prompts/: %v", err)
	}
	return strings.ToLower(strings.Join(strings.Fields(string(data)), " "))
}

// One proven proposal
// Given a day of the line with a step that ran 10 times without moving its issue,
// When the role runs,
// Then it opens one issue whose Example names the runs, their count and the
// tokens, and whose Need says who it hurts.
func TestProcessEngineerOpensOneProvenProposal(t *testing.T) {
	r := processEngineer(t)
	if !slices.Contains(r.Inputs, "runs") {
		t.Errorf("inputs %v: the day's run records (runs) are not read", r.Inputs)
	}
	if !slices.Contains(r.Intentions, "issue") {
		t.Errorf("intentions %v: the role cannot open an issue", r.Intentions)
	}
	crit, _ := filepath.Glob(filepath.Join("..", "roles", "process-engineer", "criteria", "*.md"))
	if len(crit) == 0 {
		t.Error("criteria/ holds no question saying what a well-done act is")
	}
	words := engineerWords(t)
	for _, want := range []string{"need", "example", "validation", "token", "count", "who"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: the issue's Need (who it hurts) and Example (the runs, their count, the tokens) are not asked for", want)
		}
	}
}

// Replace, not only fix
// Given the same kind of failure has had two fixes merged in two weeks,
// When the role runs,
// Then its proposal asks whether the mechanism itself should be replaced,
// and says by what.
func TestProcessEngineerAsksToReplaceTheMechanism(t *testing.T) {
	processEngineer(t)
	words := engineerWords(t)
	for _, want := range []string{"replace", "mechanism", "merged", "two"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: a failure fixed twice is not turned into a question on replacing the mechanism, by what", want)
		}
	}
}

// Nothing changed by itself
// Given any run of the role,
// When it ends,
// Then it has opened or commented issues only: no label but workline:to-refine
// on its own issues, no pull request, no setting changed.
func TestProcessEngineerChangesNothingByItself(t *testing.T) {
	r := processEngineer(t)
	for _, k := range r.Intentions {
		if !slices.Contains([]string{"issue", "comment", "note"}, k) {
			t.Errorf("intention %q: the role may do more than open or comment an issue (no label, no patch)", k)
		}
	}
	for _, k := range r.Acts {
		if !slices.Contains([]string{"issue", "comment"}, k) {
			t.Errorf("act %q: the role applies more than an issue opened or commented", k)
		}
	}
	if got := fmt.Sprint(r.Settings["issues-max"]); got != "2" {
		t.Errorf("settings issues-max is %q: the role may open at most two issues a run", got)
	}
	words := engineerWords(t)
	for _, want := range []string{"workline:to-refine", "pull request", "setting"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: the role is not told its only label and what it never changes", want)
		}
	}
}

// Not twice
// Given an open issue already covers a failure,
// When the role runs,
// Then it comments the new evidence there instead of opening a second issue.
func TestProcessEngineerCommentsOnAnOpenIssue(t *testing.T) {
	r := processEngineer(t)
	if !slices.Contains(r.Inputs, "issues") {
		t.Errorf("inputs %v: the open issues are not read, so a duplicate cannot be seen", r.Inputs)
	}
	if !slices.Contains(r.Intentions, "comment") {
		t.Errorf("intentions %v: the role cannot comment on an issue", r.Intentions)
	}
	words := engineerWords(t)
	for _, want := range []string{"comment", "already", "instead", "evidence"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: an open issue on the failure is not given the new evidence rather than a second issue", want)
		}
	}
}

// Prompt to code
// Given a role whose sampled acts of one kind give the same result each run
// and could be checked without judgement,
// When the role runs,
// Then it proposes an issue to move that part to code, showing the three
// conditions of the shared-pre-and-post decision on the recorded acts: a case
// decides it with no agent, the code gives what the agent gave on the sampled
// acts, and it saves tokens or wait time.
func TestProcessEngineerProposesMovingAPromptToCode(t *testing.T) {
	r := processEngineer(t)
	if !slices.Contains(r.Inputs, "sample") {
		t.Errorf("inputs %v: the sampled acts (sample) are not read", r.Inputs)
	}
	words := engineerWords(t)
	for _, want := range []string{"to code", "same result", "judgement", "no agent", "tokens", "wait", "three conditions"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: a repetitive part is not proposed for moving to code on the three conditions", want)
		}
	}
}

// Code to prompt
// Given a role's code that a run had to work around, or that blocked a case it
// should have passed,
// When the role runs,
// Then it proposes to move that part back to a prompt, with the runs behind it.
func TestProcessEngineerProposesMovingCodeBackToAPrompt(t *testing.T) {
	processEngineer(t)
	words := engineerWords(t)
	for _, want := range []string{"back to a prompt", "work around", "blocked", "runs"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: code that got in the way is not proposed to move back to a prompt, with its runs", want)
		}
	}
}

// Measured after
// Given a change it proposed has merged and run for its stated window,
// When the role runs,
// Then it posts the measure before and after on that issue.
func TestProcessEngineerPostsTheMeasureAfter(t *testing.T) {
	r := processEngineer(t)
	if !slices.Contains(r.Intentions, "comment") {
		t.Errorf("intentions %v: the role cannot post a measure on an issue", r.Intentions)
	}
	words := engineerWords(t)
	for _, want := range []string{"measure", "before", "after", "window", "unavailable"} {
		if !strings.Contains(words, want) {
			t.Errorf("the instruction never says %q: the measure before and after a merged change is not posted, nor said unavailable when it cannot be read", want)
		}
	}
}
