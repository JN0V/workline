package productowner

import (
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// The drafts no person answered are weighed once: the line gives them
// to the agent on one wait, then they wait on a person's yes (#3184).
// Its task said "`refine` to rewrite what would not hold", and promised
// a next run the line never gave: the agent waited for it.
func TestDraftsWeighSaysItIsTheOne(t *testing.T) {
	for _, w := range []record.Delay{{D: 24 * time.Hour}, {D: 30 * time.Minute}, {}} {
		cfg := record.Config{MovedPercent: 20, ProposalsWeighAt: 10, Wait: w}
		said := draftsDueSaid(w, []string{"Need", "Validation"})
		for _, want := range []string{
			"This is the one time these drafts are weighed",
			"what you do not ready now waits for a person's yes",
			"a Scope not confirmed in the code holds no `ready` back: the `ready` takes it as written, its `why` naming the paths that are a guess",
			// A refine beside a ready changed the spec and held the
			// ready; a refine of its own draft was kept out of the body.
			"A `ready` goes alone, no `refine` of the issue beside it",
			"at this weigh a `refine` keeps your drafts as they are",
			"names it in `correct`, with no `ready`",
		} {
			if !strings.Contains(said, want) {
				t.Errorf("wait %s: the weigh does not say %q:\n%s", w.Say(), want, said)
			}
		}
		// A note on an issue whose sections are all there is posted
		// nowhere: the weigh offers only ways that reach the issue.
		if strings.Contains(said, "`note`") {
			t.Errorf("wait %s: the weigh offers a `note`, which no one reads:\n%s", w.Say(), said)
		}
		task := said + modes(cfg, nil, 30, 0)
		// A Scope written `Guessed:` at the weigh is a refine beside the
		// ready, which holds it; one rewritten for a review alone misses
		// a no-test or a `Draft:` mark.
		for _, lie := range []string{"next run", "`refine` to rewrite", "rewritten or asked again", "is written `Guessed:` and holds no", "for a review or a comment"} {
			if strings.Contains(task, lie) {
				t.Errorf("wait %s: the weigh's task promises %q:\n%s", w.Say(), lie, task)
			}
		}
	}
}

// The system prompt the agent reads at a weigh promises no next run
// either: named code wakes no issue that holds drafts (#3184).
func TestInstructionPromisesNoNextRun(t *testing.T) {
	if text := instruction(t); strings.Contains(text, "next run") {
		t.Errorf("the prompt promises a next run the line may not give")
	}
}
