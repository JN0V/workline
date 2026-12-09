package main

import (
	"sort"
	"time"
)

// The line's facts the send-back counter reads beside the roles'
// send-backs (docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md, #2679): the developer's changes saying `Part of`, the blocks after a
// person's answer, the tester's objection answers that landed.

// opened is a change a role opened: when, and whether its description
// opens on `Part of #n`.
type opened struct {
	Role   string
	At     time.Time
	PartOf bool
}

// block is an issue the line or a role blocked (a bot set the blocked
// label). Again: it was blocked before, and a person commented on it
// since that earlier block.
type block struct {
	Number int
	At     time.Time
	Again  bool
}

// answer is the tester's answer to an objection on its Draft. Landed:
// a test kept or rewritten; not, a refused answer or code it lacks.
type answer struct {
	At     time.Time
	Landed bool
}

// lineRow is the line's facts over one period.
type lineRow struct {
	From    time.Time
	Opened  int // the developer's changes opened
	PartOf  int // of them, saying `Part of #n`
	Blocks  int // the blocks a bot set
	Again   int // of them, after a person's answer
	Answers int // the tester's objection answers
	Landed  int // of them, a test kept or rewritten
}

// lineTally counts the line's facts in [since, until), per period.
func lineTally(open []opened, blocks []block, answers []answer, since, until time.Time, by func(time.Time) time.Time) []lineRow {
	rows := map[time.Time]*lineRow{}
	at := func(t time.Time) *lineRow {
		if t.Before(since) || !t.Before(until) {
			return nil
		}
		k := by(t)
		if rows[k] == nil {
			rows[k] = &lineRow{From: k}
		}
		return rows[k]
	}
	for _, o := range open {
		if r := at(o.At); r != nil && o.Role == "developer" {
			r.Opened++
			if o.PartOf {
				r.PartOf++
			}
		}
	}
	for _, b := range blocks {
		if r := at(b.At); r != nil {
			r.Blocks++
			if b.Again {
				r.Again++
			}
		}
	}
	for _, a := range answers {
		if r := at(a.At); r != nil {
			r.Answers++
			if a.Landed {
				r.Landed++
			}
		}
	}
	out := make([]lineRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From.Before(out[j].From) })
	return out
}
