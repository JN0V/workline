package productowner

import (
	"os"
	"strings"
	"testing"
)

// instruction is the role's prompt, its spaces folded.
func instruction(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../prompts/instruction.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

// The product owner's prompt said the tester and the developer build
// from the body, never from the comments; the developer's, that a
// person's comment wins over the body (#3028). One rule now, in both:
// the product owner writes what the comment settles into the body, and
// until it is there the developer takes the comment over it. The
// developer's side is its own test. Whether the agent follows it is for
// the held-out measure.
func TestInstructionCommentWinsUntilInTheBody(t *testing.T) {
	text := instruction(t)
	for _, want := range []string{
		"you write into the Scope with a `refine`, its whole new text",
		"The tester reads the body alone; until it is there, the developer takes the comment over the body, and between two such comments the newer one",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the product owner's instruction does not say %q", want)
		}
	}
	if strings.Contains(text, "never from the comments") {
		t.Error("the product owner's instruction still says the developer builds never from the comments")
	}
}

// A person's prose Validation goes to its tests, the tester naming its
// scenarios; the prompt still told the agent to correct a Validation
// "with no scenario a test can name" (#3028). It says the tester names
// them, and to propose no rewrite only to name them.
func TestInstructionProseValidationLeftToTheTester(t *testing.T) {
	text := instruction(t)
	for _, want := range []string{
		"a person's Validation nothing in it a test can check",
		"A person's Validation in prose stays as they wrote it: the tester names its scenarios from their words; propose no rewrite of it only to name them.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the product owner's instruction does not say %q", want)
		}
	}
	if strings.Contains(text, "no scenario a test can name") {
		t.Error("the product owner's instruction still corrects a Validation for naming no scenario")
	}
}

// The rule once: Given the instruction, When it is read, Then one passage
// says how a finding is answered by the section it lies in, and no other
// passage says it otherwise (#3201): the two that did, and the task's
// copy of them, disagreed.
func TestInstructionFindingRuleOnce(t *testing.T) {
	text := instruction(t)
	const passage = "**A finding, by where it lies.**"
	if n := strings.Count(text, passage); n != 1 {
		t.Errorf("the instruction says %q %d times, want once", passage, n)
	}
	for _, want := range []string{
		"**In the Scope**, or a section yours to rewrite: rewrite it, whole, as it should read now: each decision once, the latest.",
		"**In a person's Need, Validation, example or steps**: never answered in the Scope alone.",
		"When it is settled (**Ask only what is open**, below)",
		"When nothing settles it, `ask`, with the answer you would take.",
		"The check of a stated fact",
		"say so in your `refine`'s `why`",
		"A reply that does not answer your question leaves it open",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the instruction does not say %q", want)
		}
	}
	for _, gone := range []string{
		"**Correct rather than ask.**",
		"answer a finding there by rewriting it, never by asking",
		"is answered in the Scope: no `correct`",
		"an answer to the reviewer's question —",
		"**Before asking**: sort what the finding asks.",
		"When the issue, a comment of theirs or the repository settles it",
	} {
		if strings.Contains(text, gone) {
			t.Errorf("the instruction still says %q", gone)
		}
	}
}

// A person's settled choice stood only in the passage on a reviewer's
// finding: a Scope the role rewrote for its own reason had no line
// keeping it (#3199). Given the instruction, When it is read, Then the
// rule is said once, beside the rewrite of the Scope, outside that
// passage.
func TestInstructionSettledChoiceOverAnyRewrite(t *testing.T) {
	text := instruction(t)
	const rule = "Keep every choice a person settled: their word stands over yours."
	if n := strings.Count(text, rule); n != 1 {
		t.Errorf("the instruction says %q %d times, want once", rule, n)
	}
	if !strings.Contains(text, "A section it has is never rewritten, but the Scope and those the task says are yours to rewrite. "+rule) {
		t.Errorf("the instruction does not say %q beside the rewrite of the Scope", rule)
	}
	if !strings.Contains(text, "each decision once, the latest. - **In a person's") {
		t.Error("the finding passage still holds its own copy of the rule")
	}
}

// The rule on what to ask was narrowed to a reviewer's finding and to
// "the section or their example" (#3218): a question another role
// raised, which the issue's Scope answered, was put to the reporter.
// Given the instruction, When it is read, Then one passage, outside the
// finding's, rules every question to a person: the issue, any of its
// sections, its comments and the repository settle it, whoever raised
// it; what is settled is said where, on the issue — in a `note` when
// nothing else on it is posted, a held ready's why never is (review of
// #3220) —, and a scenario it makes checkable is kept.
func TestInstructionAskOnlyWhatIsOpen(t *testing.T) {
	text := instruction(t)
	const passage = "**Ask only what is open.**"
	if n := strings.Count(text, passage); n != 1 {
		t.Fatalf("the instruction says %q %d times, want once", passage, n)
	}
	rule := text[strings.Index(text, passage):]
	rule = rule[:strings.Index(rule[len(passage):], "**")+len(passage)]
	for _, want := range []string{
		"every question to a person",
		"a question another role raised, a reviewer's finding included",
		"neither the issue — any of its sections, its Scope too —, its comments nor the repository settles",
		"say where: the section and its words, in `why`, or in a `note` naming the issue when nothing else you propose on it is posted",
		"keep a scenario its text makes checkable",
		"a choice a person wrote, in any section",
	} {
		if !strings.Contains(rule, want) {
			t.Errorf("the passage %q does not say %q", passage, want)
		}
	}
	for _, gone := range []string{
		"Never ask what the issue, its comments or the repository settle",
		"what the section or their example already holds",
		"a choice a section states",
	} {
		if strings.Contains(text, gone) {
			t.Errorf("the instruction still says %q", gone)
		}
	}
}
