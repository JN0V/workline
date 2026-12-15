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
// split or a person, never a narrowing nor a grant (#2383).
func TestBackstopSaidAsksASplit(t *testing.T) {
	lineSizes(t)
	at := []string{"**workline's line** blocks this issue.\n\n<!-- workline:line-record {\"state\":\"blocked\",\"from\":\"ready\",\"sized\":[\"ready\"],\"size-of\":\"developer\",\"backstop\":1600000} -->\n<!-- workline:sticky=line/state -->"}
	spent := func() string { return "2M fresh tokens" }
	is := forge.Issue{ID: 3, Body: "## Need\n\nI want to multiply and divide.\n"}
	got := backstopSaid(is, at, false, "2M fresh tokens spent on it, all runs, reaching its backstop of 1.6M", "the line woke you on it", spent)
	for _, want := range []string{"at its backstop", "`split` with `too-big: true`", "`blocked`, `person: true`", "Never `ready`, `unblock`, `refine` nor `size`"} {
		if !strings.Contains(got, want) {
			t.Errorf("backstopSaid lacks %q:\n%q", want, got)
		}
	}
	if part := backstopSaid(forge.Issue{ID: 4, Body: "Part of #3.\n\n## Need\n\nI want to divide.\n"}, at, false, "w", "n", spent); strings.Contains(part, "`split` with") || !strings.Contains(part, "no `split`") {
		t.Errorf("a part is offered a split:\n%s", part)
	}
	crossed := []string{"<!-- workline:line-record {\"state\":\"blocked\",\"from\":\"ready\",\"sized\":[\"ready\"],\"size-of\":\"developer\"} -->\n<!-- workline:sticky=line/state -->"}
	if got := backstopSaid(is, crossed, false, "w", "n", spent); got != "" {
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
	if got := backstopSaid(is, at, false, "w", "n", func() string { return "s" }); got != "" {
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
