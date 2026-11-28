package developer

import (
	"os"
	"strings"
	"testing"
)

// developerPrompt reads a prompt of the developer, its lines joined
// and its spaces collapsed: the prompt wraps its sentences.
func developerPrompt(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../prompts/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

func wantInPrompt(t *testing.T, name string, phrases ...string) {
	t.Helper()
	text := developerPrompt(t, name)
	for _, want := range phrases {
		if !strings.Contains(text, want) {
			t.Errorf("the developer's %s does not say %q", name, want)
		}
	}
}

// Past the budget, it stops and says so.
// Given an issue whose text states a size budget of about 200 lines,
// When the developer's change passes it, Then it stops adding code, and
// `Not done:` opens with the budget, its count and what is left.
func TestInstructionStopsPastTheSizeBudget(t *testing.T) {
	wantInPrompt(t, "instruction.md",
		"A size budget the issue states (lines, files): count your change against it as you go.",
		"Past it, stop: `Not done:` opens with the budget, your count and what is left.",
	)
}

// Never cut to fit.
// Given the same issue, When the change is near the budget, Then the
// developer does not compress or drop needed code to meet the number:
// the count is a size signal only.
func TestInstructionNeverCutsToFitTheBudget(t *testing.T) {
	wantInPrompt(t, "instruction.md",
		"The count is a size signal, never a target: do not cut needed code to meet it.",
	)
}

// The owner's latest words.
// Given a person of the project commented after the issue was written
// to ask one more thing, When the developer ends, Then its change does
// it, or `Not done:` names it.
func TestInstructionAnswersTheOwnersLatestComments(t *testing.T) {
	wantInPrompt(t, "instruction.md",
		"The latest comments of the project's people on the issue: each thing they ask is done, or named in `Not done:`.",
	)
}

// A cited decision as the project cites it.
// Given a project whose agent instructions say a cited decision is a
// link, When the developer writes a code comment citing one, Then no
// bare code is left in its diff: the prompt tells it to cite as the
// project's agent instructions say, and stays generic (no "ADR" word).
func TestInstructionCitesADecisionAsTheProjectDoes(t *testing.T) {
	wantInPrompt(t, "instruction.md",
		"A decision or issue you cite in a code comment or doc: cite it as the project's agent instructions say, never as a bare code.",
	)
	if text := developerPrompt(t, "instruction.md"); strings.Contains(text, "ADR") || strings.Contains(text, "workline/") {
		t.Error("the developer's instruction names ADR or a workline path: roles work on any project")
	}
}

// Nothing changes within the budget.
// Given an issue with no budget and no later comment, When the developer
// ends, Then its closing words are as today: the instruction keeps the
// sentences that shape them, and the policy does not repeat the new ones.
func TestInstructionKeepsItsClosingWords(t *testing.T) {
	wantInPrompt(t, "instruction.md",
		"a part you leave, or only a person may do, you say in a `Not done:` note.",
		"Each sentence of the issue's Validation, Verification and steps: the line of your code that does it and the test that proves it",
		"A part you cannot do here (the CI's workflows, a measure on a device, a file refused to you) goes in `Not done:`, never shown done.",
	)
	wantInPrompt(t, "policy.md",
		"Never edit an acceptance test the tester wrote; object to it instead.",
		"Never merge, approve, label, close or move an issue.",
	)
	if text := developerPrompt(t, "policy.md"); strings.Contains(text, "size budget") || strings.Contains(text, "latest comments") {
		t.Error("the developer's policy repeats the instruction's new bullets")
	}
}
