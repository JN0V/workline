package reviewer

import (
	"testing"

	"github.com/JN0V/workline/internal/base/reviewmark"
)

// The tester's answer is matched to its finding by its title on the same
// file, its line moved; one with no title, by its line alone.
func TestAnswerToByTitle(t *testing.T) {
	answers := []reviewmark.Answer{{Where: "p.py:31", Title: "no test for a comma amount", Reason: "r"}}
	if r, ok := answerTo(answers, "p.py:33", "Important: no test for a comma amount"); !ok || r != "r" {
		t.Fatal("an answer missed once its finding's line moved")
	}
	if _, ok := answerTo(answers, "p.py:31", "Important: no test for a negative amount"); ok {
		t.Fatal("an answer read for another finding on its line")
	}
	if _, ok := answerTo([]reviewmark.Answer{{Where: "p.py:31", Reason: "r"}}, "p.py:31", "Important: anything"); !ok {
		t.Fatal("an answer before titles missed on its line")
	}
}
