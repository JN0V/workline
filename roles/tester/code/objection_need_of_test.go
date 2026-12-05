package tester

import "testing"

// The agent's `need:` note is read whatever its case or bold; `needs:`,
// code lacked, and a reply naming the need later are not it (#2678).
func TestNeedOf(t *testing.T) {
	for _, c := range []struct {
		notes []string
		why   string
		ok    bool
	}{
		{[]string{"need: the scenario asks for integers"}, "the scenario asks for integers", true},
		{[]string{"**Need:** the scenario is wrong"}, "the scenario is wrong", true},
		{[]string{"Kept: it holds", "  NEED: decimals"}, "decimals", true},
		{[]string{"needs: lib.sh — the code"}, "", false},
		{[]string{"Read as an objection to the test, not to the need: it holds"}, "", false},
		{nil, "", false},
	} {
		why, ok := needOf(c.notes)
		if why != c.why || ok != c.ok {
			t.Errorf("needOf(%q) = %q, %v; want %q, %v", c.notes, why, ok, c.why, c.ok)
		}
	}
}
