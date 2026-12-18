package acts

import (
	"testing"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// The reason of a block is read from the line's record, as written; the
// last record first; none, or one with no version, "" (#2679).
func TestBlockedWhy(t *testing.T) {
	rec := func(why string) string {
		return `**workline's line** keeps this record. <!-- workline:sticky=line/state --> <!-- workline:line-record {"state":"blocked","hops":1,"why":"` + why + `","v":1} -->`
	}
	for _, c := range []struct {
		comments []string
		want     string
	}{
		{[]string{rec("the tester refused its tests")}, "the tester refused its tests"},
		{[]string{rec("old"), "a person's word", rec("new")}, "new"},
		{[]string{`<!-- workline:line-record {"why":"not sticky"} -->`}, ""},
		{[]string{rec("new"), `<!-- workline:sticky=line/state --> <!-- workline:line-record {"state":"blocked","why":"before v"} -->`}, ""},
		{[]string{"nothing"}, ""},
		{nil, ""},
	} {
		if got := record.BlockedWhy(c.comments); got != c.want {
			t.Errorf("BlockedWhy(%q) = %q, want %q", c.comments, got, c.want)
		}
	}
}
