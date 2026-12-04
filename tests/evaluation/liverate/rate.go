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

// row is one role's count over one week.
type row struct {
	Role     string
	Week     time.Time // its Monday, UTC
	Judged   int
	SentBack int
}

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

// weekly counts, per role and week, the items a person judged and those
// they sent back:
//   - a developer's or a tester's change, by the week it closed: judged
//     when merged or commented by a person; sent back when a later head
//     followed a person's comment;
//   - the reviewer, on each developer change sent back: sent back when its
//     verdict on the head the person judged was success, a pass the
//     person overruled;
//   - the product owner, on each issue it set ready, by that week: sent
//     back when a person undid it.
//
// Only items in [since, until) count. No target, no threshold: raw counts.
func weekly(changes []change, ready []readied, since, until time.Time) []row {
	counts := map[[2]string]*row{}
	add := func(role string, at time.Time, sentBack bool) {
		if at.Before(since) || !at.Before(until) {
			return
		}
		w := monday(at)
		k := [2]string{role, w.Format(time.DateOnly)}
		r := counts[k]
		if r == nil {
			r = &row{Role: role, Week: w}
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
		if !rows[i].Week.Equal(rows[j].Week) {
			return rows[i].Week.Before(rows[j].Week)
		}
		return rows[i].Role < rows[j].Role
	})
	return rows
}
