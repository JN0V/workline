package acts

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Placeable says why a priority or an effort cannot be written on an
// issue where the project keeps it, src (ADR-0040): a token that reads
// none of the field's values, never read as empty; a parent's GitLab
// weight, summed from its parts'; a value in another place — never
// written over, nor mirrored —; no label of the family, nor option of the
// field, carrying the level; "" when it can. The plan asks it, and the
// applying job again before it writes.
func Placeable(src scale.Source, is forge.Issue, l int) (rule, why string) {
	axis := src.Family.Scale.Axis
	where := src.Place()
	if src.Field.Blind != "" {
		return axis + "-blind", fmt.Sprintf("%s: its values are never read as empty, and nothing is written in %s", src.Field.Blind, where)
	}
	if parts := record.Parts(is); src.Weight && len(parts) > 0 {
		return axis + "-parent", fmt.Sprintf("a parent of %s: GitLab sums its parts' weights into its own, never written", record.IssueList(parts))
	}
	if there := src.Elsewhere(record.On(is)); len(there) > 0 {
		var here []string
		for _, n := range is.Labels {
			if src.Family.Of(n) > 0 && !src.Native() {
				here = append(here, n)
			}
		}
		if len(src.Read(record.On(is))) > 0 && src.Native() {
			here = append(here, where)
		}
		if len(here) > 0 {
			return axis + "-elsewhere", fmt.Sprintf("its %s is in two places, %s and %s: nothing is written on it; a person keeps one",
				axis, strings.Join(here, ", "), strings.Join(there, ", "))
		}
		return axis + "-elsewhere", fmt.Sprintf("its %s is in %s, not in %s where the project keeps it: nothing is written on it, never in two places",
			axis, strings.Join(there, ", "), where)
	}
	if _, ok := src.Family.Label(l); !ok {
		what := "no label of " + where
		if src.Native() {
			what = "no option of " + where
		}
		return axis + "-no-label", fmt.Sprintf("%s carries %s: a person creates one, or maps one to it under `names` in the settings",
			what, src.Family.Scale.Name(l))
	}
	return "", ""
}

// Before says an issue's place in the order, to put it back: its
// priority and its milestone.
func Before(is forge.Issue) string {
	m := "no milestone"
	if is.Milestone != "" {
		m = "milestone " + is.Milestone
	}
	return scale.Said(record.Priority(is)) + ", " + m
}

// Released says whether a tag named after the milestone exists: the
// release it was for is out.
func Released(repo, milestone string) bool {
	if milestone == "" {
		return false
	}
	return exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/tags/"+milestone).Run() == nil
}

// NextMilestone is the nearest open milestone not released, in the
// milestones' order (CompareDue); "" when there is none.
func NextMilestone(repo string, open []forge.Milestone) string {
	var left []forge.Milestone
	for _, m := range open {
		if !Released(repo, m.Title) {
			left = append(left, m)
		}
	}
	sort.SliceStable(left, func(i, j int) bool { return record.CompareDue(left[i], left[j]) < 0 })
	if len(left) == 0 {
		return ""
	}
	return left[0].Title
}

// HiddenLevel is the level an issue's state records for a value the role
// set in a field visible to organization members only, on a public
// repository: set, never shown (ADR-0040).
const HiddenLevel = -1

// axisOf is where the project keeps what an act sets: a priority (order)
// or an effort; false for another act.
func axisOf(c record.Proposal) (scale.Source, bool) {
	switch c.Do {
	case "order":
		return scale.Used.Priority, true
	case "effort":
		return scale.Used.Effort, true
	}
	return scale.Source{}, false
}

// onceSaid says a level the role set, as say does; one recorded hidden,
// never shown.
func onceSaid(l int, say func(int) string) string {
	if l == HiddenLevel {
		return scale.HiddenSaid
	}
	return say(l)
}
