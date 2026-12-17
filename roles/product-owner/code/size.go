package productowner

// An issue's size, the product owner's to judge (ADR-0064, step 4): at
// ready, predicted against its normal; on a run too big for its role,
// asked. Past it, the issue is split — `split` turns on where it is off
// by the role's default, never where the project set it off — or granted
// the tier large.

import (
	"fmt"
	"github.com/JN0V/workline/internal/base/tokens"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"slices"
	"strconv"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
)

// noSplit says why is is offered no split for its size, "" when it is:
// a part of a split (depth 1, §4), a project that set split off, or a
// bug whose reproduction test is not written yet (first, testsFirst).
func noSplit(is forge.Issue, off bool, first string) string {
	switch {
	case off:
		return "this project allows no splits (`split` off in its settings): grant it, or leave it to a person"
	case record.PartOf(is.Body) > 0:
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
	if kind, _ := record.KindOf(is.Labels); kind != record.KindBug || !runsTester {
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
	return "; or split it, when its parts each pass their own scenarios apart: `split` with `too-big: true`, 2 parts or more, then `blocked`, `person: true`: a person accepts it from what its parts deliver"
}

// grantSaid is the grant a size question offers an issue with no tier
// yet, its need atomic: `size` with `tier: large`, then `unblock` it
// where.
func grantSaid(where string) string {
	return fmt.Sprintf("its need atomic — no smaller %s nor part of it passes its own scenarios apart — `size` with `tier: %s` — every size target of its runs ×%d — then `unblock` it %s (where the modes below say `size: propose`, it is only proposed: then `blocked`, `person: true`)",
		worktext.Name(worktext.Scope), record.TierLarge, record.TierFactor(record.TierLarge), where)
}

// backstopSaid is the size question on is when the line blocked it at
// its backstop (contract.BackstopAsked, #2383): its runs in all reached
// it, so a narrower Scope lifts nothing; split it into new issues, each
// with its own backstop, or, with no tier yet (tier), grant it `large`,
// which doubles its backstop, and unblock it where (#2947). A person's
// when neither is open, or the one open does not fit. "" for any other
// size question.
func backstopSaid(is forge.Issue, comments []string, off bool, tier, why, news, where string, spent func() string) string {
	if contract.BackstopAsked == nil || !contract.BackstopAsked(comments) {
		return ""
	}
	person := func(why string) string {
		return fmt.Sprintf("`blocked`, `person: true`, why %s: a person gives it `%s` or splits it by hand", why, record.LabelSizeXLarge)
	}
	split := "split it into new issues, when its parts each pass their own scenarios apart: `split` with `too-big: true`, 2 parts or more, each counted on its own backstop, then `blocked`, `person: true`: a person accepts it from what its parts deliver"
	no := noSplit(is, off, "")
	lifts := fmt.Sprintf("and a narrower %s lifts nothing; `%s` doubles it", worktext.Name(worktext.Scope), record.LabelSizeLarge)
	never := "Never `ready` nor `refine` on it, nor `unblock` but after that `size`"
	var decide string
	switch {
	case tier != "":
		lifts = fmt.Sprintf("and a narrower %s lifts nothing; its size tier is `%s` already, and past %s a tier is a person's", worktext.Name(worktext.Scope), record.TierLabel(tier), record.TierLarge)
		never = "Never `ready`, `unblock`, `refine` nor `size` on it"
		decide = split + "; or " + person("no part of it passes its own scenarios apart")
		if no != "" {
			decide = person("it is not split") + " (no `split`: " + no + ")"
		}
	case no != "":
		decide = grantSaid(where) + "; or " + person("its need is not atomic") + " (no `split`: " + no + ")"
	default:
		// Both open, which one said once (ADR-0064, §3): no person's.
		decide = split + "; or, " + grantSaid(where) + ". Split or grant: split when its parts each pass their own scenarios apart; when none can — one cause, a change no half of proves — grant it, never split it"
	}
	return fmt.Sprintf("Blocked (%s), at its backstop: %s. Read again because %s. Spent on it so far: %s. Its runs in all reached its backstop: no role runs on it again as it is, %s. Decide one, its `why` one plain line: %s. %s.\n",
		record.LabelBlocked, why, news, spent(), lifts, decide, never)
}

// predictSaid asks for is's size at ready, against its normal (§2): split
// or granted before any token is spent on it. None for a parent split
// already: its parts carry its size. None when the line's normals are
// not linked (contract.IssueNormal nil).
func predictSaid(b forge.Backlog, open []forge.Issue, is forge.Issue, st *record.State, off bool, first string) string {
	if len(record.SplitInto(is, st)) > 0 || contract.IssueNormal == nil {
		return ""
	}
	n, measured := contract.IssueNormal(b, open, is)
	from := "the seed, until about 10 issues of its kind are done here"
	if measured {
		from = "this project's own, its 85th percentile"
	}
	var past []string
	switch noSplit(is, off, first) {
	case "":
		past = append(past, "`split` it with `too-big: true`, 2 parts or more, each passing its own scenarios apart, and no `ready` on it")
	case first:
		// A bug, its tests first (#1212): readied so, the line asks its
		// split once the tester wrote them, before the developer.
		past = append(past, "its parts each passing their own scenarios apart, `ready` it with `too-big: true`: "+first+", so it goes to its tests first, and the line asks you its split once they are written, before the developer takes it")
	}
	if record.SizeTier(is.Labels) == "" {
		past = append(past, fmt.Sprintf("its need one no part proves apart, `size` with `tier: %s`, then `ready`", record.TierLarge))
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
	return fmt.Sprintf("Its size, before `ready`: predict what the line's runs on it will spend, from its %s's files, its scenarios and its effort, against its normal here: %s fresh tokens an issue of its kind (%s). Well past it: %s. Within it, nothing more.\n",
		worktext.Name(worktext.Scope), tokens.Tokens(n), from, said)
}

// spentSaid is what is spent so far against its normal and its backstop,
// told the product owner asked on its size (contract.SpentSaid); "not
// read" when the line's reading is not linked.
func spentSaid(b forge.Backlog, open []forge.Issue, is forge.Issue, comments []string) string {
	if contract.SpentSaid == nil {
		return "not read"
	}
	return contract.SpentSaid(b, open, is, comments)
}
