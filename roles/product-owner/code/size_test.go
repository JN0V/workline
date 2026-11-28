package productowner

import "testing"

// An issue's own line budget is found in its plurals and common synonyms,
// and a count of lines with no budget's wording is none (#2381).
func TestLineBudget(t *testing.T) {
	for body, want := range map[string]string{
		"past +40 non-test Go lines, stop and ask":   "past +40 non-test Go lines, stop and ask",
		"- +300 lines, budgets are tight":            "+300 lines, budgets are tight",
		"+200 lines, the limits":                     "+200 lines, the limits",
		"+300 lines max":                             "+300 lines max",
		"Budget: +40 non-test Go lines at most":      "Budget: +40 non-test Go lines at most",
		"+50 lines capped":                           "+50 lines capped",
		"it adds +1 more line to the log":            "",
		"```\n+300 lines max\n```":                   "",
		"no budget here":                             "",
		"the pastry adds +3 lines of stoppered text": "",
	} {
		if got := lineBudget(body); got != want {
			t.Errorf("lineBudget(%q) = %q, want %q", body, got, want)
		}
	}
}
