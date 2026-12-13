package states

import (
	"errors"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// TestBacklogDueUrgent: an Urgent issue (priority 1) with no state or in
// to-refine, labelled since the last backlog run started, makes one due,
// Ready full; never once read, further on, at priority 2, while a run
// waits or the runs are unread, nor with no product owner on schedule
// (#2322).
func TestBacklogDueUrgent(t *testing.T) {
	on := "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 1}}\n"
	off := "routing: {events: {issue: [tester, developer]}, wip: {ready: 1}}\n"
	urgent := func(labels ...string) []forge.Issue {
		return []forge.Issue{{ID: 1, Labels: []string{"workline:ready"}}, {ID: 41, Labels: labels}}
	}
	at10 := map[int][]forge.LabelEvent{41: {{Label: "workline:priority/1", Added: true, Note: forge.Note{Created: "2026-11-16T10:00:00Z"}}}}
	at10p2 := map[int][]forge.LabelEvent{41: {{Label: "workline:priority/2", Added: true, Note: forge.Note{Created: "2026-11-16T10:00:00Z"}}}}
	before := "2026-11-16T09:00:00Z/2026-11-16T09:05:00Z"
	for _, c := range []struct {
		name   string
		config string
		open   []forge.Issue
		events map[int][]forge.LabelEvent
		last   string
		want   bool
	}{
		{"no state, no run before", on, urgent("workline:priority/1"), at10, "none", true},
		{"no state, labelled since the last run", on, urgent("workline:priority/1"), at10, before, true},
		{"to-refine, labelled since the last run", on, urgent("workline:priority/1", "workline:to-refine"), at10, before, true},
		{"read by the run since", on, urgent("workline:priority/1"), at10, "2026-11-16T10:05:00Z/2026-11-16T10:15:00Z", false},
		{"in ready", on, urgent("workline:priority/1", "workline:ready"), at10, before, false},
		{"in tests", on, urgent("workline:priority/1", "workline:needs-tests"), at10, before, false},
		{"priority 2", on, urgent("workline:priority/2"), at10p2, before, false},
		{"a run waits", on, urgent("workline:priority/1"), at10, "waiting", false},
		{"the runs unread", on, urgent("workline:priority/1"), at10, "unread", false},
		{"no product owner on schedule", off, urgent("workline:priority/1"), at10, before, false},
	} {
		due, said, err := BacklogDue(lineConfig(t, c.config), t.TempDir(), &labelBook{events: c.events}, c.open, c.last)
		if err != nil || due != c.want || c.want && !strings.Contains(said, "#41") {
			t.Errorf("%s: BacklogDue = %v, %q, %v; want %v, naming #41", c.name, due, said, err, c.want)
		}
	}
}

// TestBacklogDueUrgentLabelsUnread: an Urgent issue whose label events
// cannot be read is never taken for one read already: BacklogDue returns
// the error, naming the issue, and no run due on a guess (#2322).
func TestBacklogDueUrgentLabelsUnread(t *testing.T) {
	cfg := lineConfig(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 1}}\n")
	open := []forge.Issue{{ID: 1, Labels: []string{"workline:ready"}}, {ID: 41, Labels: []string{"workline:priority/1"}}}
	due, said, err := BacklogDue(cfg, t.TempDir(), &labelBook{err: errors.New("the forge is down")}, open, "2026-11-16T09:00:00Z/2026-11-16T09:05:00Z")
	if due || said != "" || err == nil || !strings.Contains(err.Error(), "#41") || !strings.Contains(err.Error(), "the forge is down") {
		t.Errorf("BacklogDue = %v, %q, %v; want false, \"\", an error naming #41", due, said, err)
	}
}

// partBook is a backlog whose label events read but for the issues in err.
type partBook struct {
	labelBook
	err map[int]error
}

func (p *partBook) LabelEvents(id int) ([]forge.LabelEvent, error) {
	return p.events[id], p.err[id]
}

// TestBacklogDueUrgentGoesOn: one Urgent issue whose labels are unread
// stops not the check: another, labelled since the last run, still makes
// one due, the unread one said (#2322).
func TestBacklogDueUrgentGoesOn(t *testing.T) {
	cfg := lineConfig(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 1}}\n")
	open := []forge.Issue{{ID: 1, Labels: []string{"workline:ready"}}, {ID: 40, Labels: []string{"workline:priority/1"}}, {ID: 41, Labels: []string{"workline:priority/1"}}}
	b := &partBook{labelBook{events: map[int][]forge.LabelEvent{41: {{Label: "workline:priority/1", Added: true, Note: forge.Note{Created: "2026-11-16T10:00:00Z"}}}}},
		map[int]error{40: errors.New("the forge is down")}}
	due, said, err := BacklogDue(cfg, t.TempDir(), b, open, "2026-11-16T09:00:00Z/2026-11-16T09:05:00Z")
	if !due || !strings.Contains(said, "#41") || err == nil || !strings.Contains(err.Error(), "#40") {
		t.Errorf("BacklogDue = %v, %q, %v; want due for #41, #40 said unread", due, said, err)
	}
}

// TestBacklogDueUrgentAnswered: an Urgent issue with no state, labelled
// before the last backlog run, makes one due when a person commented on
// it since that run started: nothing else reads their answer. Not for
// the line's own comment, nor in to-refine, where the comment's own
// event wakes the product owner (#2707).
func TestBacklogDueUrgentAnswered(t *testing.T) {
	cfg := lineConfig(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 1}}\n")
	at10 := map[int][]forge.LabelEvent{41: {{Label: "workline:priority/1", Added: true, Note: forge.Note{Created: "2026-11-16T10:00:00Z"}}}}
	last := "2026-11-16T10:05:00Z/2026-11-16T10:15:00Z"
	line := forge.Note{Body: "1 question for a person\n\n<!-- workline:sticky=reviewer/spec -->", Author: "workline[bot]", Bot: true, Created: "2026-11-16T10:12:00Z"}
	answer := forge.Note{Body: "The second one.", Author: "alice", Insider: true, Created: "2026-11-16T10:20:00Z"}
	early := forge.Note{Body: "Urgent, please.", Author: "alice", Insider: true, Created: "2026-11-16T10:01:00Z"}
	for _, c := range []struct {
		name   string
		labels []string
		notes  []forge.Note
		want   bool
	}{
		{"no state, a person's answer since", []string{"workline:priority/1"}, []forge.Note{line, answer}, true},
		{"no state, the line's question alone", []string{"workline:priority/1"}, []forge.Note{line}, false},
		{"no state, a person's comment before the run", []string{"workline:priority/1"}, []forge.Note{early, line}, false},
		{"to-refine, a person's answer since", []string{"workline:priority/1", "workline:to-refine"}, []forge.Note{line, answer}, false},
		{"priority 2, a person's answer since", []string{"workline:priority/2"}, []forge.Note{line, answer}, false},
	} {
		open := []forge.Issue{{ID: 1, Labels: []string{"workline:ready"}}, {ID: 41, Labels: c.labels, Author: "alice", Insider: true}}
		b := &labelBook{events: at10, notes: map[int][]forge.Note{41: c.notes}}
		due, said, err := BacklogDue(cfg, t.TempDir(), b, open, last)
		if err != nil || due != c.want || c.want && !strings.Contains(said, "#41") {
			t.Errorf("%s: BacklogDue = %v, %q, %v; want %v, naming #41", c.name, due, said, err, c.want)
		}
	}
}
