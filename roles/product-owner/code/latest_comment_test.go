package productowner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Not done stands (#2646): Given a person's latest comment, When the task
// quotes it — the issue set aside on the same body, or not —, Then it says
// when it was written, to the minute, and that their latest word decides;
// among the issue's comments, the latest of a person is named with its time.
func TestLatestCommentQuotedWithItsTime(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann", Body: "## Need\n\nEvery row."}
	early := forge.Note{Author: "ann", Insider: true, Body: "Seen weekly too.", Created: "2026-10-08T06:30:00Z"}
	last := forge.Note{Author: "ann", Insider: true, Body: "Not done: the empty file is left.", Created: "2026-10-09T09:41:00Z"}
	notes := []forge.Note{early, last}

	woken := commented(last, is, &record.State{}, notes)
	if !strings.Contains(woken, "(@ann on 2026-10-09 at 09:41Z)") || !strings.Contains(woken, "Their latest word decides your act") {
		t.Errorf("the comments not read are quoted without the latest one's time:\n%s", woken)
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
