package productowner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Not done stands (#2646): Given a person's latest comment, When the task
// quotes it — the issue set aside on the same body, or not —, Then it says
// when it was written, to the minute, once (what their latest word
// decides is the instruction's, #3201); among the issue's comments, the
// latest of a person is named with its time.
func TestLatestCommentQuotedWithItsTime(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann", Body: "## Need\n\nEvery row."}
	early := forge.Note{Author: "ann", Insider: true, Body: "Seen weekly too.", Created: "2026-10-08T06:30:00Z"}
	last := forge.Note{Author: "ann", Insider: true, Body: "Not done: the empty file is left.", Created: "2026-10-09T09:41:00Z"}
	notes := []forge.Note{early, last}

	woken := commented(last, is, &record.State{}, notes)
	if !strings.Contains(woken, "@ann on 2026-10-09 at 09:41Z:\n> Not done") || strings.Count(woken, "2026-10-09") != 1 {
		t.Errorf("the comments not read are quoted without the latest one's time, or with it twice:\n%s", woken)
	}
	back := commented(last, is, &record.State{Aside: record.BodyDigest(is.Body)}, notes)
	if !strings.Contains(back, "Brought back by a comment from @ann on 2026-10-09:") || !strings.Contains(back, "Written at 09:41Z") {
		t.Errorf("the comment that brought it back is quoted without its time:\n%s", back)
	}

	var b strings.Builder
	writeIssue(&b, "product-owner", 3, is, &record.State{}, notes, nil, map[int]bool{}, nil, "")
	if !strings.Contains(b.String(), "The latest word of a person on it: @ann's comment above on 2026-10-09 at 09:41Z, beginning \"Not done: the empty file is left.\"") {
		t.Errorf("among the comments, the latest of a person is not named:\n%s", b.String())
	}
}

// Given a state an older engine wrote on a held ask (answer-held and
// answer-asked), the reporter's one comment still the one counted, When
// the task quotes it, Then it does not say a `ready` was held: none was.
// A held ready, with no answer-asked, still says so.
func TestOlderHeldAskNotToldAsAHeldReady(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann", Body: "## Need\n\nEvery row."}
	answer := forge.Note{Author: "ann", Body: "Not sure.", Created: "2026-12-01T10:00:00Z"}
	notes := []forge.Note{answer}
	const said = "Your `ready` on it was held last run"

	asked := commented(answer, is, &record.State{AnswerHeld: 1, AnswerAsked: "Which rows are lost: the last one, or any?"}, notes)
	if strings.Contains(asked, said) {
		t.Errorf("an older engine's held ask is told as a held ready:\n%s", asked)
	}
	ready := commented(answer, is, &record.State{AnswerHeld: 1}, notes)
	if !strings.Contains(ready, said) {
		t.Errorf("a held ready is not said:\n%s", ready)
	}
}
