package productowner

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// The size question on an issue the line blocked at its backstop asks a
// split or a person, never a narrowing nor a grant (#2383).
func TestBackstopSaidAsksASplit(t *testing.T) {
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
