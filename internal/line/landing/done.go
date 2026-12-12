package landing

// What a merge leaves open (#999): once an issue is closed, the tester's
// Draft of it is closed, naming the merge request that carried its tests
// or saying none did (#2379), and the closed issue keeps none of the
// line's states. Follow tends both on each run — a push to the default
// branch, gardening's night —, so a Draft or an issue an earlier run
// missed is tended by the next.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/runner"
)

// settleDone closes the tester's Drafts whose issue is closed, and takes
// the states' labels off the closed issues bearing one; open, the
// branches of the roles' open merge requests. A forge that could not be
// read is said, a warning: the next run tends what this one could not.
func settleDone(f forge.Forge, open, states []string, res *runner.Result) string {
	drafts, cleared := 0, 0
	warn := func(where string, err error) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "done-not-tended", Level: "warn", Where: where,
			Message: "what a merge left open could not be tended here, the next run tries again: " + err.Error()})
	}
	for _, branch := range open {
		n := testmark.BranchIssue(branch) // its tester's Draft
		if n == 0 {
			continue
		}
		is, err := f.Issue(n)
		if err != nil {
			warn(branch, err)
			continue
		}
		if !is.Closed {
			continue
		}
		why := closedBy(f, *is)
		if err := f.CloseMergeRequest(branch, "Closed by workline: "+why+".", forge.Marker("closed")); err != nil {
			warn(branch, err)
			continue
		}
		drafts++
		res.Findings = append(res.Findings, verdict.Finding{Rule: "draft-closed", Where: branch, Message: why})
	}
	closed, err := closedBearing(f, states)
	if err != nil {
		warn("the closed issues", err)
	}
	for _, is := range closed {
		var off []string
		for _, l := range states {
			if slices.Contains(is.Labels, l) {
				off = append(off, l)
			}
		}
		if len(off) == 0 {
			continue
		}
		where := fmt.Sprintf("#%d", is.ID)
		if err := f.Label(forge.Target{Kind: "issue", ID: is.ID}, nil, off); err != nil {
			warn(where, err)
			continue
		}
		cleared++
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-cleared", Where: where,
			Message: "closed, it is off the line: " + strings.Join(off, ", ") + " taken off"})
	}
	return fmt.Sprintf("%d tester's Drafts of a closed issue closed, %d closed issues' states taken off", drafts, cleared)
}

// closedBy says why an issue's Draft is closed: the merge request that
// carried its tests, as the forge names it, or none (#2379).
func closedBy(f forge.Forge, is forge.Issue) string {
	why := fmt.Sprintf("#%d is closed", is.ID)
	if is.Reason == "not_planned" || is.Reason == "duplicate" {
		return why + " as " + strings.ReplaceAll(is.Reason, "_", " ") + ": its tests have nothing left to prove"
	}
	if b, ok := f.(forge.Backlog); ok {
		if closers, err := b.Closers(is.ID); err == nil {
			for _, c := range closers {
				if c.Kind == "pull-request" {
					return why + " by " + c.Ref + ", the merge request that carried its tests"
				}
			}
		}
	}
	if s, found, err := record.ReadSymptom(f, is.ID); err == nil && found && s.Kept > 0 {
		return why + fmt.Sprintf(": its tests are carried by merge request !%d", s.Kept)
	}
	return why + ": no merge request carried its tests, which stay on this branch"
}

// closedBearing is the closed issues bearing one of labels: a call a
// label where the forge lists them so, else every issue read once.
func closedBearing(f forge.Forge, labels []string) ([]forge.Issue, error) {
	if len(labels) == 0 {
		return nil, nil
	}
	if l, ok := f.(forge.Labelled); ok {
		var out []forge.Issue
		seen := map[int]bool{}
		for _, label := range labels {
			found, err := l.ClosedLabelled(label)
			if err != nil {
				return out, err
			}
			for _, is := range found {
				if !seen[is.ID] {
					seen[is.ID] = true
					out = append(out, is)
				}
			}
		}
		return out, nil
	}
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil, errors.New("this forge lists no issues: the closed ones keep their states")
	}
	all, err := b.AllIssues()
	return slices.DeleteFunc(all, func(is forge.Issue) bool {
		return !is.Closed || !slices.ContainsFunc(labels, func(l string) bool { return slices.Contains(is.Labels, l) })
	}), err
}

// settleMerges closes the issues the merge requests merged outside the
// forge say they close, as a forge does on a merge (#1282): the local
// forge's, merged with git. Before settleDone, which takes their states
// off.
func settleMerges(s forge.Settler, res *runner.Result) string {
	settled, err := s.SettleMerges()
	if err != nil {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "done-not-tended", Level: "warn", Where: "the merged merge requests",
			Message: "what a merge left open could not be tended here, the next run tries again: " + err.Error()})
	}
	closed := 0
	for _, m := range settled {
		for _, n := range m.Issues {
			closed++
			res.Findings = append(res.Findings, verdict.Finding{Rule: "issue-closed", Where: fmt.Sprintf("#%d", n),
				Message: fmt.Sprintf("!%d, which says it closes it, is merged into %s", m.MergeRequest, m.Base)})
		}
	}
	return fmt.Sprintf("%d merge requests merged with git, %d of the issues they close closed", len(settled), closed)
}
