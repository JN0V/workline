package main

import (
	"sort"
	"time"
)

// change is a pull or merge request the line opened, as its forge tells it.
type change struct {
	Role    string    // the role whose branch it is: developer, tester
	Number  int       // the forge's number
	Closed  time.Time // merged or closed; zero while open
	Merged  bool
	Commits []commit    // oldest first
	Persons []time.Time // when a person commented on it
}

// commit is a head of a change, with the reviewer's verdict on it:
// success, failure, or "" when none was given.
type commit struct {
	At      time.Time
	Verdict string
}

// readied is an issue the line set ready: the product owner's hand-over.
// Undone: a person then took off the ready label, or a label the line
// had put on the issue before.
type readied struct {
	Number int
	At     time.Time
	Undone bool
}

// row is one role's count over one period: a week or a day.
type row struct {
	Role     string
	From     time.Time // the period's first instant, UTC: a Monday, or a day
	Judged   int
	SentBack int
}

// Accepted: judged and not sent back.
func (r row) Accepted() int { return r.Judged - r.SentBack }

// judged: the change was merged, or a person said something on it.
func (c change) judged() bool { return c.Merged || len(c.Persons) > 0 }

// sentBackAt is the first comment of a person a later head followed: the
// change was sent back then. Zero when it never was.
func (c change) sentBackAt() time.Time {
	for _, p := range c.Persons {
		for _, h := range c.Commits {
			if h.At.After(p) {
				return p
			}
		}
	}
	return time.Time{}
}

// headAt is the head a person judged at t: the last commit before it.
func (c change) headAt(t time.Time) (commit, bool) {
	var last commit
	found := false
	for _, h := range c.Commits {
		if h.At.After(t) {
			break
		}
		last, found = h, true
	}
	return last, found
}

// monday is the week t falls in, by its Monday at 00:00 UTC.
func monday(t time.Time) time.Time {
	t = t.UTC()
	d := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-d, 0, 0, 0, 0, time.UTC)
}

// dayOf is the day t falls in, at 00:00 UTC.
func dayOf(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// weekly is tally by week.
func weekly(changes []change, ready []readied, since, until time.Time) []row {
	return tally(changes, ready, since, until, monday)
}

// tally counts, per role and period (by: its first instant), the items in [since, until) a person
// judged and those they sent back: a developer's or tester's closed
// change, the reviewer's verdict on a change sent back, an issue the line
// set ready (docs/spec/conformance/live-rate.md says each).
func tally(changes []change, ready []readied, since, until time.Time, by func(time.Time) time.Time) []row {
	counts := map[[2]string]*row{}
	add := func(role string, at time.Time, sentBack bool) {
		if at.Before(since) || !at.Before(until) {
			return
		}
		w := by(at)
		k := [2]string{role, w.Format(time.DateOnly)}
		r := counts[k]
		if r == nil {
			r = &row{Role: role, From: w}
			counts[k] = r
		}
		r.Judged++
		if sentBack {
			r.SentBack++
		}
	}
	for _, c := range changes {
		if c.Closed.IsZero() || !c.judged() {
			continue
		}
		back := c.sentBackAt()
		add(c.Role, c.Closed, !back.IsZero())
		if c.Role == "developer" && !back.IsZero() {
			if h, ok := c.headAt(back); ok && h.Verdict != "" {
				add("reviewer", c.Closed, h.Verdict == "success")
			}
		}
	}
	for _, r := range ready {
		add("product-owner", r.At, r.Undone)
	}
	rows := make([]row, 0, len(counts))
	for _, r := range counts {
		rows = append(rows, *r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].From.Equal(rows[j].From) {
			return rows[i].From.Before(rows[j].From)
		}
		return rows[i].Role < rows[j].Role
	})
	return rows
}
