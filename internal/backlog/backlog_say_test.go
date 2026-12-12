package backlog

import (
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// One line a move. Given an issue moved to ready in three runs on one
// day, each for the same reason, When the product owner writes its
// comment, Then the move shows once.
func TestSayShowsAMoveOnce(t *testing.T) {
	line := "Moved #9 to ready: its need and scope are complete."
	s := record.State{Confirmed: "abc", Did: []record.Did{
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: line},
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: line},
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: line},
	}}
	want := "**The product owner**, on 2026-11-04:\n\n- " + line
	if got := s.Say(); got != want {
		t.Errorf("say:\n%q\nwant\n%q", got, want)
	}
}

// Two reasons, two lines. Given two moves to ready on one day for
// different reasons, When the comment is written, Then both show; a
// line a person accepted is no other than the same line done alone only
// when it renders the same.
func TestSayShowsTwoReasonsTwice(t *testing.T) {
	s := record.State{Confirmed: "abc", Did: []record.Did{
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: "Moved #9 to ready: its need is complete."},
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: "Moved #9 to ready: its drafts were accepted."},
	}}
	want := "**The product owner**, on 2026-11-04:\n\n- Moved #9 to ready: its need is complete.\n- Moved #9 to ready: its drafts were accepted."
	if got := s.Say(); got != want {
		t.Errorf("two reasons:\n%q\nwant\n%q", got, want)
	}
	acc := record.State{Confirmed: "abc", Did: []record.Did{
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: "Moved #9 to ready: its need is complete."},
		{Act: "ready", Level: record.Normal, Day: "2026-11-04", Line: "Moved #9 to ready: its need is complete.", Yes: "@bob"},
	}}
	wantAcc := "**The product owner**, on 2026-11-04:\n\n- Moved #9 to ready: its need is complete.\n- Moved #9 to ready: its need is complete. Accepted by bob."
	if got := acc.Say(); got != wantAcc {
		t.Errorf("the same line, one accepted by a person:\n%q\nwant\n%q", got, wantAcc)
	}
}

// Already ready, nothing to say. Given an issue already ready, When a
// run records ready again, Then no new line is added: the comment still
// shows the move once.
func TestReadyRecordedAgainAddsNoLine(t *testing.T) {
	defer func(c func() time.Time) { clock.Now = c }(clock.Now)
	clock.Now = func() time.Time { return time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC) }
	p := &Plan{config: record.Config{Level: record.Normal}}
	ready := record.Proposal{Do: "ready", Issue: 9, Why: "its need and scope are complete."}
	p.recordDid(ready) // the run that moved it
	p.recordDid(ready) // a run after, on the issue already ready
	var st record.State
	p.stateOf(9, &st)
	got := st.Say()
	want := "**The product owner**, on 2026-11-04:\n\n- Moved #9 to ready: its need and scope are complete."
	if got != want {
		t.Errorf("after ready recorded twice, say:\n%q\nwant\n%q", got, want)
	}
	if n := strings.Count(got, "Moved #9 to ready"); n != 1 {
		t.Errorf("the move shows %d times, want once", n)
	}
}
