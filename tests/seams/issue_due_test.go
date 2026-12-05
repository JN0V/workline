package seams

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line"
	"github.com/JN0V/workline/internal/routing"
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

// Seam 5, the comment's event against the tick's backlog trigger
// (ADR-0063, #2707): every open issue is due, waiting on someone named,
// or done. An issue is due when the event on it wakes its state's role,
// or when the tick finds a backlog run due for it. On 2026-12-03 the
// owner answered the spec reviewer's question on #2669, Urgent, with no
// state: the comment woke no role, no backlog run was due, and it sat 5
// hours until a label was put by hand.
func TestEveryOpenIssueIsDue(t *testing.T) {
	for _, c := range []struct {
		name string
		is   forge.FakeItem
		last string
		red  string
	}{
		{"Urgent, no state, labelled since the last backlog run", urgent(1, ""), "2026-12-03T08:00:00Z/2026-12-03T08:10:00Z", ""},
		{"Urgent, in refine, a person's answer", urgent(1, "workline:to-refine", question, answer), lastBacklogRun, ""},
		{"Urgent, no state, a person's answer to a question", urgent(1, "", question, answer), lastBacklogRun, "#2707"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.red != "" {
				t.Skip("red: " + c.red)
			}
			w := newWorld(t, "routing: {events: {schedule: [product-owner], issue: [product-owner, tester, developer]}}\n")
			f, spec := w.fake(forge.FakeState{Issues: []forge.FakeItem{c.is}})
			// The event of the last thing that happened on the issue, as
			// the forge's workflow routes it; listing, nothing started.
			res := line.Run("issue", engine.Options{Repo: w.repo, RolesDir: rolesDir, AI: "none", Forge: spec,
				Target: &forge.Target{Kind: "issue", ID: c.is.ID}, Inputs: map[string]string{line.ReconcileInput: "list"}})
			woken := slices.Contains(res.Due, c.is.ID)
			cfg, err := routing.Load(w.repo)
			if err != nil {
				t.Fatal(err)
			}
			open, err := f.Issues()
			if err != nil {
				t.Fatal(err)
			}
			due, why, unread := line.BacklogDue(cfg, w.repo, f, open, c.last)
			if unread != nil {
				t.Fatal(unread)
			}
			if !woken && !due {
				t.Errorf("#%d is neither due nor waiting on someone named: its event wakes no role (%s), and no backlog run is due (%q)", c.is.ID, res.Summary, why)
			}
		})
	}
}
