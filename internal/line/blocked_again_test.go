package line

import (
	"slices"
	"strings"
	"testing"
	"time"

	wlclock "github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/routing"
)

// blockedAgain is the record the line writes when it blocks again from
// refine an issue the product owner moved out of Blocked because #2, which
// it waits on, closed: the old record, then its step's record in refine
// (as `due` makes it), then the block. It returns the issue on body, its
// comments and that record.
func blockedAgain(t *testing.T, now time.Time, body string) (forge.Issue, []string, Record) {
	t.Helper()
	is := forge.Issue{ID: 3, Body: body, Labels: []string{"workline:blocked"}}
	talk := []string{"Please decide."}
	old := Record{State: BlockedState, Body: bodyHash(body), Hops: 3, From: "refine", Since: "2026-11-30T09:00:00Z",
		Closed: []int{2}, Revisited: now.Add(-10 * time.Minute).Format(time.RFC3339)}
	inRefine, ok := due(nil, routing.State{Name: "refine"}, is, "", "", old, true)
	if !ok {
		t.Fatal("due: the issue left Blocked, its step is not due")
	}
	if !slices.Equal(inRefine.Closed, []int{2}) || inRefine.Revisited != old.Revisited {
		t.Errorf("out of Blocked, the record has Closed %v, Revisited %q; want [2], %q carried over", inRefine.Closed, inRefine.Revisited, old.Revisited)
	}
	return is, talk, blocking(inRefine, "refine", "the product owner found it still waits", talk)
}

// readBlocked reads the blocked issue as the next reconcile does: its
// comments the line's record and the person's, the open issues listed.
func readBlocked(t *testing.T, is forge.Issue, rec Record, talk []string, open []forge.Issue) (*stateStep, *Result) {
	t.Helper()
	days := 7
	cfg := &routing.Config{Events: map[string][]string{IssueEvent: {"product-owner"}}, Revisit: &days}
	b := &counted{comments: append([]string{recordComment(t, rec)}, talk...), open: open, calls: map[string]int{}}
	res := &Result{}
	step, write, err := revisit(res, cfg, b, is, &open)
	if err != nil {
		t.Fatal(err)
	}
	if write != nil {
		t.Errorf("write = %+v, want none: its record is there", write)
	}
	return step, res
}

// TestBlockedAgainStaysBlocked: Given an issue the product owner moved out
// of Blocked because an issue it waits on closed, When the line blocks it
// again from refine on the same text and comments, Then the next run reads
// it blocked with no news, and calls no agent.
func TestBlockedAgainStaysBlocked(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	defer func(c func() time.Time) { wlclock.Now = c }(wlclock.Now)
	wlclock.Now = func() time.Time { return now }
	is, talk, rec := blockedAgain(t, now, "## Need\n\nI want to multiply.\n\nBlocked by #2.")
	if rec.State != BlockedState || rec.From != "refine" || !slices.Contains(rec.Closed, 2) {
		t.Errorf("record = %+v, want blocked from refine with #2 known closed", rec)
	}
	step, res := readBlocked(t, is, rec, talk, []forge.Issue{is}) // #2 is not open: closed
	if step != nil {
		t.Fatalf("step = %+v, want none: no agent for a blocker seen closed before", step)
	}
	if f := res.Findings[len(res.Findings)-1]; f.Rule != "state-blocked-quiet" {
		t.Errorf("finding = %+v, want state-blocked-quiet", f)
	}
}

// TestBlockedAgainWakesOnNews: Given that same issue blocked again, When a
// person comments on it, Then the product owner reads it again. A body
// edit, and a blocker that closes after the block, wake it too, and only
// they: a blocker seen closed before is no news.
func TestBlockedAgainWakesOnNews(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	defer func(c func() time.Time) { wlclock.Now = c }(wlclock.Now)
	wlclock.Now = func() time.Time { return now }
	one := "## Need\n\nI want to multiply.\n\nBlocked by #2."
	two := "## Need\n\nI want to multiply.\n\nBlocked by #2, #4."
	for _, c := range []struct {
		name    string
		body    string // the body when it was blocked
		now     string // the body at the next read, "" for the same
		extra   []string
		want    string
		notWant []string
	}{
		{"a person's comment", one, "", []string{"Fixed upstream."}, "a comment was written or edited on it", []string{"#2", "body"}},
		{"its body edited", one, one + "\n\nAlso it must be fast.", nil, "its body was edited", []string{"#2", "comment"}},
		{"another blocker closed", two, "", nil, "#4, which it waits on, is closed", []string{"#2", "comment", "body"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			is, talk, rec := blockedAgain(t, now, c.body)
			if c.now != "" {
				is.Body = c.now
			}
			step, _ := readBlocked(t, is, rec, append(slices.Clone(talk), c.extra...), []forge.Issue{is}) // no blocker open
			if step == nil {
				t.Fatal("step = nil, want the product owner woken: there is news")
			}
			got := step.inputs["revisit"]
			if !strings.Contains(got, c.want) {
				t.Errorf("revisit = %q, want %q in it", got, c.want)
			}
			for _, n := range c.notWant {
				if strings.Contains(got, n) {
					t.Errorf("revisit = %q, want no %q in it", got, n)
				}
			}
			if step.inputs["revisit-from"] != "refine" {
				t.Errorf("revisit-from = %q, want refine", step.inputs["revisit-from"])
			}
		})
	}
}
