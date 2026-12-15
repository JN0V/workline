package developer

// The per-issue backstop on a review round (ADR-0064, §5, the panel of
// 2026-11-08): an issue whose runs reached its backstop gets no round
// more. The round is not run, said on its pull request, kept open, and
// its issue goes to the blocked state, as past the last round (handOff).
// The line then asks the product owner on its size, once, to split it
// or grant it a tier (#2383, #2947), else a person decides: its reason
// (contract.Backstop) says so.

import (
	"fmt"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// stopped is what a round its issue's backstop stops writes: the issue
// blocked, why on it and on the pull request. No round is counted.
func stopped(r round, repo string, issue int) []intent.Intention {
	add, remove := []string{record.LabelBlocked}, []string{record.LabelReady}
	if line, err := routing.Load(repo); err == nil {
		if ad, rm, err := line.Move("blocked"); err == nil {
			add, remove = ad, rm
		}
	}
	return []intent.Intention{
		{Kind: "label", Value: map[string]any{"issue": issue, "add": add, "remove": remove}},
		sayOn(issue, record.Said(who, "blocks this issue", r.Backstop,
			fmt.Sprintf("no review round runs on merge request %d, kept open; the line asks the product owner on its size, unless it was asked already, then a person decides; no delay answers for a person", r.MR))),
		{Kind: "comment", Value: map[string]any{"sticky": "round", "body": fmt.Sprintf(
			"**Blocked at its backstop**: no review round runs. #%d is blocked, its reason on it; this pull request stays open.\n\n%s.", issue, r.Backstop)}},
	}
}
