package states

// What `workline tick` asks the line (ADR-0069 §2): the decisions kept
// here, read by the tick, never written twice.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// BacklogDue says whether a backlog run is due, and why: an Urgent issue
// (priority 1, read in the project's own priority labels or workline's) with
// no state or in `refine`, labelled since the last backlog run started, or
// with no state and a person's comment since (#2707); one whose labels or
// comments are unread in unread; then Ready below its target, counted as the gate into
// Ready counts it (readyBelow), and moved since that run, or it readied one
// (backlogDue); else false and "". last is that run: `<started>/<updated>`,
// `none`, `waiting`, `unread`.
func BacklogDue(cfg *routing.Config, repo string, b forge.Backlog, open []forge.Issue, last string) (due bool, why string, unread error) {
	effortScheme(repo, b, open) // the scheme read, or workline's own labels kept: the product owner's run says a bad setting
	start, ok := labeledAt(strings.Split(last, "/")[0])
	for _, is := range open {
		if st, in := cfg.StateOf(is.Labels); (ok || last == "none" || last == "") && (!in || st.Name == "refine") &&
			record.Priority(is) == 1 && slices.Contains(cfg.Events["schedule"], "product-owner") {
			events, err := b.LabelEvents(is.ID)
			if err != nil {
				unread = errors.Join(unread, fmt.Errorf("#%d, %s: its labels: %w", is.ID, scale.Priority.Name(1), err))
			}
			for _, e := range events {
				if at, ok := labeledAt(e.Created); ok && e.Added && scale.Used.Priority.Family.Of(e.Label) == 1 && at.After(start) {
					return true, fmt.Sprintf("#%d is %s, labelled since the last backlog run: one is due", is.ID, scale.Priority.Name(1)), unread
				}
			}
			if in {
				continue // in refine, a person's comment wakes the product owner on its own event
			}
			notes, err := b.Notes(forge.Target{Kind: "issue", ID: is.ID})
			if err != nil && !errors.Is(err, forge.ErrAuthorsUnknown) {
				unread = errors.Join(unread, fmt.Errorf("#%d, %s: its comments: %w", is.ID, scale.Priority.Name(1), err))
			}
			for _, n := range record.Counted(notes, is) {
				if at, ok := labeledAt(n.Created); ok && at.After(start) {
					return true, fmt.Sprintf("#%d is %s, with no state, and a person commented since the last backlog run: one is due", is.ID, scale.Priority.Name(1)), unread
				}
			}
		}
	}
	t := newTally()
	t.repo = repo
	below, n, err := readyBelow(cfg, b, t, open)
	if err != nil {
		unread = errors.Join(unread, fmt.Errorf("the issues in Ready the developer can take: %w", err))
	}
	if !below {
		return false, "", unread
	}
	due, said := backlogDue(cfg, b, open, last)
	return due, fmt.Sprintf("Ready %d below %d: %s", n, cfg.Limit(readyState), said), unread
}
