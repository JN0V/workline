package productowner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner/contract"
)

// lineSizes stands for the line's readings of sizes, which the engine's
// command links (contract.BackstopAsked and its kin); a role's tests never
// import the line: its record holding a backstop is one at its backstop.
func lineSizes(t *testing.T) {
	asked, normal, spent := contract.BackstopAsked, contract.IssueNormal, contract.SpentSaid
	t.Cleanup(func() { contract.BackstopAsked, contract.IssueNormal, contract.SpentSaid = asked, normal, spent })
	contract.BackstopAsked = func(comments []string) bool {
		for _, c := range comments {
			if strings.Contains(c, "workline:line-record") && strings.Contains(c, `"backstop":`) {
				return true
			}
		}
		return false
	}
	contract.IssueNormal = func(forge.Backlog, []forge.Issue, forge.Issue) (int, bool) { return 400000, true }
	contract.SpentSaid = func(forge.Backlog, []forge.Issue, forge.Issue, []string) string { return "2M fresh tokens" }
}

// The size question on an issue the line blocked at its backstop asks a
// split or, with no tier yet, a grant of `large` then `unblock`; with a
// tier, a split or a person, never a narrowing nor a grant (#2383,
// #2947).
func TestBackstopSaidAsksASplit(t *testing.T) {
	lineSizes(t)
	at := []string{"**workline's line** blocks this issue.\n\n<!-- workline:line-record {\"state\":\"blocked\",\"from\":\"ready\",\"sized\":[\"ready\"],\"size-of\":\"developer\",\"backstop\":1600000} -->\n<!-- workline:sticky=line/state -->"}
	spent := func() string { return "2M fresh tokens" }
	is := forge.Issue{ID: 3, Body: "## Need\n\nI want to multiply and divide.\n"}
	why, where := "2M fresh tokens spent on it, all runs, reaching its backstop of 1.6M", "`to: ready`, the state it was blocked from"
	got := backstopSaid(is, at, false, "", why, "the line woke you on it", where, spent)
	for _, want := range []string{"at its backstop", "`split` with `too-big: true`", "`size` with `tier: large`", "then `unblock` it `to: ready`", "Split or grant", "nor `unblock` but after that `size`"} {
		if !strings.Contains(got, want) {
			t.Errorf("backstopSaid with no tier lacks %q:\n%q", want, got)
		}
	}
	if strings.Contains(got, "`blocked`, `person: true`, why") {
		t.Errorf("backstopSaid offers a person's beside a split and a grant:\n%q", got)
	}
	large := backstopSaid(is, at, false, record.TierLarge, why, "n", where, spent)
	for _, want := range []string{"`split` with `too-big: true`", "`blocked`, `person: true`, why no part", "Never `ready`, `unblock`, `refine` nor `size`"} {
		if !strings.Contains(large, want) {
			t.Errorf("backstopSaid at `large` lacks %q:\n%q", want, large)
		}
	}
	if strings.Contains(large, "`size` with") {
		t.Errorf("backstopSaid at `large` offers a grant:\n%q", large)
	}
	part := forge.Issue{ID: 4, Body: "Part of #3.\n\n## Need\n\nI want to divide.\n"}
	if got := backstopSaid(part, at, false, "", "w", "n", where, spent); strings.Contains(got, "`split` with") || !strings.Contains(got, "no `split`") || !strings.Contains(got, "`size` with `tier: large`") {
		t.Errorf("a part is offered a split, or no grant:\n%s", got)
	}
	if got := backstopSaid(part, at, false, record.TierLarge, "w", "n", where, spent); strings.Contains(got, "`split` with") || strings.Contains(got, "`size` with") || !strings.Contains(got, "`blocked`, `person: true`") {
		t.Errorf("a part at `large` is offered more than a person's:\n%s", got)
	}
	crossed := []string{"<!-- workline:line-record {\"state\":\"blocked\",\"from\":\"ready\",\"sized\":[\"ready\"],\"size-of\":\"developer\"} -->\n<!-- workline:sticky=line/state -->"}
	if got := backstopSaid(is, crossed, false, "", "w", "n", where, spent); got != "" {
		t.Errorf("a crossing's size question read as the backstop's: %s", got)
	}
}

// The line's readings not linked, the product owner reads none: no
// question is the backstop's, no size is predicted, the spend is said not
// read.
func TestSizesUnlinkedReadNone(t *testing.T) {
	lineSizes(t)
	contract.BackstopAsked, contract.IssueNormal, contract.SpentSaid = nil, nil, nil
	at := []string{"<!-- workline:line-record {\"state\":\"blocked\",\"backstop\":1600000} -->"}
	is := forge.Issue{ID: 3, Body: "## Need\n\nI want to multiply and divide.\n"}
	if got := backstopSaid(is, at, false, "", "w", "n", "`to: refine`", func() string { return "s" }); got != "" {
		t.Errorf("backstopSaid with no line linked: %q", got)
	}
	if got := predictSaid(nil, nil, is, &record.State{}, false, ""); got != "" {
		t.Errorf("predictSaid with no line linked: %q", got)
	}
	if got := spentSaid(nil, nil, is, at); got != "not read" {
		t.Errorf("spentSaid with no line linked: %q", got)
	}
}

// Linked, predictSaid asks the size against the normal the line reads.
func TestPredictSaidReadsTheLinesNormal(t *testing.T) {
	lineSizes(t)
	is := forge.Issue{ID: 3, Body: "## Need\n\nI want to multiply and divide.\n"}
	got := predictSaid(nil, nil, is, &record.State{}, false, "")
	for _, want := range []string{"Its size, before `ready`", "this project's own, its 85th percentile", "`split` it with `too-big: true`"} {
		if !strings.Contains(got, want) {
			t.Errorf("predictSaid lacks %q:\n%q", want, got)
		}
	}
	if got := spentSaid(nil, nil, is, nil); got != "2M fresh tokens" {
		t.Errorf("spentSaid does not read the line's: %q", got)
	}
}
