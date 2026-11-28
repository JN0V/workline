package productowner

// An issue's size, the product owner's to judge (ADR-0064, step 4): at
// ready, predicted against its normal; on a run too big for its role,
// asked. Past it, the issue is split — `split` turns on where it is off
// by the role's default, never where the project set it off — or granted
// the tier large.

import (
	"fmt"
	"github.com/JN0V/workline/internal/kit/testmark"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JN0V/workline/internal/backlog"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line"
	"github.com/JN0V/workline/internal/work"
)

// noSplit says why is is offered no split for its size, "" when it is:
// a part of a split (depth 1, §4), a project that set split off, or a
// bug whose reproduction test is not written yet (first, testsFirst).
func noSplit(is forge.Issue, off bool, first string) string {
	switch {
	case off:
		return "this project allows no splits (`split` off in its settings): grant it, or leave it to a person"
	case backlog.PartOf(is.Body) > 0:
		return "a part of a split is never split again"
	case first != "":
		return first
	}
	return ""
}

// testsFirst says why a bug is offered no split yet at refine, "" when
// it may be split (#1212): a bug goes to its tests first, the tester
// writing the reporter's symptom as a red test on its Draft, then it is
// split, the line asking it once they are (predictSaid). None where the
// line runs no tester.
func testsFirst(f any, is forge.Issue, runsTester bool) string {
	if kind, _ := backlog.KindOf(is.Labels); kind != backlog.KindBug || !runsTester {
		return ""
	}
	if m, ok := f.(interface {
		OpenMergeRequests(prefix string) ([]string, error)
	}); ok {
		if drafts, err := m.OpenMergeRequests(testmark.TestsBranch); err == nil && slices.Contains(drafts, testmark.TestsBranch+strconv.Itoa(is.ID)) {
			return ""
		}
	}
	return "a bug is split once the tester wrote its reproduction test, on its Draft"
}

// splitSaid is the split a size question offers on is, or why none. A
// bug asked on its size, blocked, may be split before its tests: a run
// crossed it, the tester's own perhaps, or its tests are written (#1212).
func splitSaid(is forge.Issue, off bool) string {
	if why := noSplit(is, off, ""); why != "" {
		return " (no `split`: " + why + ")"
	}
	return "; or split it, when its parts each pass their own scenarios apart: `split` with `too-big: true`, 2 to 6 parts, then `blocked`, `person: true`: a person accepts it from what its parts deliver"
}

// predictSaid asks for is's size at ready, against its normal (§2): split
// or granted before any token is spent on it. None for a parent split
// already: its parts carry its size.
func predictSaid(b forge.Backlog, open []forge.Issue, is forge.Issue, st *backlog.State, off bool, first string) string {
	if len(backlog.SplitInto(is, st)) > 0 {
		return ""
	}
	n, measured := line.IssueNormal(b, open, is)
	from := "the seed, until about 10 issues of its kind are done here"
	if measured {
		from = "this project's own, its 85th percentile"
	}
	var past []string
	switch noSplit(is, off, first) {
	case "":
		past = append(past, "`split` it with `too-big: true`, 2 to 6 parts each passing its own scenarios apart, and no `ready` on it")
	case first:
		// A bug, its tests first (#1212): readied so, the line asks its
		// split once the tester wrote them, before the developer.
		past = append(past, "its parts each passing their own scenarios apart, `ready` it with `too-big: true`: "+first+", so it goes to its tests first, and the line asks you its split once they are written, before the developer takes it")
	}
	if backlog.SizeTier(is.Labels) == "" {
		past = append(past, fmt.Sprintf("its need one no part proves apart, `size` with `tier: %s`, then `ready`", backlog.TierLarge))
	}
	if len(past) == 0 {
		return ""
	}
	said := past[0]
	if len(past) > 1 {
		said += "; or, " + past[1]
	}
	if why := noSplit(is, off, first); off && why != "" {
		said += " (no `split`: " + why + ")"
	}
	scen := len(work.Scenarios(work.ByMeaning(is.Body)[work.Validation].Text))
	own := "Its body sets no line budget of its own"
	if b := lineBudget(is.Body); b != "" {
		own = fmt.Sprintf("Its body sets its own line budget, %q: weigh it as you weigh its normal, say it next to your prediction, and past it no plain `ready`", b)
	}
	return fmt.Sprintf("Its size, before `ready`: predict what the line's runs on it will spend, from its %s's files, its %d scenario%s, its effort and the line budget it sets itself, against its normal here: %s fresh tokens an issue of its kind (%s). %s. Well past either: %s. Within them, still say your prediction in your comment on the issue, and that it is within its normal of %s fresh tokens.\n",
		work.Name(work.Scope), scen, map[bool]string{true: "", false: "s"}[scen == 1], line.Tokens(n), from, own, said, line.Tokens(n))
}

// budgetLine finds a line of an issue's own words naming a count of
// lines, and budgetWord the wording that makes it a budget, not a "+1
// more line" of a Need or a scenario.
var (
	budgetLine = regexp.MustCompile(`(?i)\+\s?\d[\d,]*\b[^\n]*?\blines?\b`)
	budgetWord = regexp.MustCompile(`(?i)\b(budget(s|ed)?|past|stop(s|ped)?|at most|no more than|up to|limit(s|ed)?|caps?|capped|max(imum)?|ceiling)\b`)
)

// lineBudget is the line budget is's body sets in its own words, the
// first line out of a code fence naming "+N … lines" with a budget's
// wording, "" when none (#2381).
func lineBudget(body string) string {
	fenced := false
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
		}
		if !fenced && budgetLine.MatchString(l) && budgetWord.MatchString(l) {
			return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "-*"))
		}
	}
	return ""
}

// spentSaid is what is spent so far against its normal and its backstop,
// told the product owner asked on its size (line.SpentSaid).
func spentSaid(b forge.Backlog, open []forge.Issue, is forge.Issue, comments []string) string {
	return line.SpentSaid(b, open, is, comments)
}
