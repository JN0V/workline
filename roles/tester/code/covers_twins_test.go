package tester

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/worktext"
)

// Two scenarios whose names differ only in case each keep the entry that
// names them exactly; the lenient match is for an entry naming none
// exactly (principle 15: a guess may only pass).
func TestHeldTwinsExactFirst(t *testing.T) {
	sc := []worktext.Scenario{{Name: "nobody waits for it"}, {Name: "Nobody waits for it"}, {Name: "Restart"}}
	entries := []declared{
		{Scenario: "nobody waits for it", Tests: []string{"test_a"}},
		{Scenario: "**Nobody waits for it:**", Tests: []string{"test_b"}},
		{Scenario: "restart", Tests: []string{"test_c"}},
	}
	tested, _, findings := held(entries, sc)
	if len(findings) != 0 {
		t.Errorf("findings %+v", findings)
	}
	for name, want := range map[string][]string{"nobody waits for it": {"test_a"}, "Nobody waits for it": {"test_b"}, "Restart": {"test_c"}} {
		if got := tested[name]; !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
