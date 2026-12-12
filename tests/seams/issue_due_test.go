package seams

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// The backlog run the tick last saw: started and ended on 2026-12-03,
// after the issues below were labelled, before the person's answer.
const lastBacklogRun = "2026-12-03T12:00:00Z/2026-12-03T12:10:00Z"

// urgent is an issue as #2669 was opened on 2026-12-03 at 09:27 UTC: a
// bug of priority 1, with the state given, and the comments on it.
func urgent(id int, state string, comments ...forge.FakeComment) forge.FakeItem {
	labels := []string{"bug", "workline:priority/1"}
	events := []forge.LabelEvent{{Label: "workline:priority/1", Added: true, Writer: true,
		Note: forge.Note{Author: "JN0V", Insider: true, Created: "2026-12-03T09:27:00Z"}}}
	if state != "" {
		labels = append(labels, state)
		events = append(events, forge.LabelEvent{Label: state, Added: true, Writer: true,
			Note: forge.Note{Author: "JN0V", Insider: true, Created: "2026-12-03T09:27:00Z"}})
	}
	return forge.FakeItem{ID: id, Title: "An owner's comment holds a pull request", Labels: labels, LabelEvents: events, Author: "JN0V", Insider: true,
		Body: "## Need\n\nA person who comments on a pull request needs it merged once answered.\n", Comments: comments}
}

// The spec reviewer's question for a person, and the person's answer.
var (
	question = forge.FakeComment{Created: "2026-12-03T12:06:00Z", Own: true, Body: "**workline reviewer**, its spec — 1 finding on the spec.\n\n" +
		"1 question for a person: which of the two holds is meant?\n\n<!-- workline:spec-review body=3b604a36dc36 round=1 open=1 in= -->\n\n<!-- workline:sticky=reviewer/spec -->"}
	answer = forge.FakeComment{Created: "2026-12-03T14:24:00Z", Author: "JN0V", Insider: true, Body: "The second one: the hold of a comment with no answer."}
)

// Seam 5 is the event on an issue against the tick's backlog trigger:
// every open issue is due, waiting on someone named, or done. An issue
// is due when the event on it wakes its state's role, or when the tick
// finds a backlog run due for it; one of the two must take it.

// dueBy asks both about the one open issue is: whether the event of the
// last thing that happened on it wakes its state's role (listing,
// nothing started), and whether the tick, its last backlog run given,
// finds one due. said is what each answered, for a failure.
func dueBy(t *testing.T, is forge.FakeItem, last string) (woken, backlog bool, said string) {
	t.Helper()
	w := newWorld(t, "routing: {events: {schedule: [product-owner], issue: [product-owner, tester, developer]}}\n")
	f, spec := w.fake(forge.FakeState{Issues: []forge.FakeItem{is}})
	res := states.Run("issue", runner.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none", Forge: spec,
		Target: &forge.Target{Kind: "issue", ID: is.ID}, Inputs: map[string]string{states.ReconcileInput: "list"}})
	cfg, err := routing.Load(w.repo)
	if err != nil {
		t.Fatal(err)
	}
	open, err := f.Issues()
	if err != nil {
		t.Fatal(err)
	}
	due, why, unread := states.BacklogDue(cfg, w.repo, f, open, last)
	if unread != nil {
		t.Fatal(unread)
	}
	return slices.Contains(res.Due, is.ID), due, "the event: " + res.Summary + "; the tick: " + why
}

// The normal hand-off: an Urgent issue with no state, labelled since the
// last backlog run, is the tick's, a backlog run due; in refine, a
// person's answer on it is the event's, which wakes the product owner.
func TestSeam5_NormalEveryOpenIssueIsDue(t *testing.T) {
	t.Run("Urgent, no state, labelled since the last backlog run: the tick's", func(t *testing.T) {
		woken, backlog, said := dueBy(t, urgent(1, ""), "2026-12-03T08:00:00Z/2026-12-03T08:10:00Z")
		if woken || !backlog {
			t.Errorf("woken by its event = %v, a backlog run due = %v, want the backlog run alone (%s)", woken, backlog, said)
		}
	})
	t.Run("Urgent, in refine, a person's answer: the event's", func(t *testing.T) {
		woken, _, said := dueBy(t, urgent(1, "workline:to-refine", question, answer), lastBacklogRun)
		if !woken {
			t.Errorf("a person's answer on an issue in refine wakes no role (%s)", said)
		}
	})
}

// The incident (#2707): on 2026-12-03 the owner answered the spec
// reviewer's question on #2669, Urgent, with no state: the comment woke
// no role, no backlog run was due, and it sat 5 hours until a label was
// put by hand.
func TestSeam5_IncidentEveryOpenIssueIsDue(t *testing.T) {
	t.Skip("red: #2707")
	woken, backlog, said := dueBy(t, urgent(1, "", question, answer), lastBacklogRun)
	if !woken && !backlog {
		t.Errorf("#1 is neither due nor waiting on someone named (%s)", said)
	}
}
