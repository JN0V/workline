package runner

import (
	"strings"
	"testing"
)

// A title left whole: Given an issue not opened past issues-max, its
// title long and on two lines, When the run names it, Then its title is
// said on one line, whole: the only trace of what was left.
func TestTitlesLeftAreSaidWhole(t *testing.T) {
	long := strings.Repeat("a long title word ", 12) + "\nits end"
	said := titlesSaid([]string{long, "Short"})
	if !strings.Contains(said, "word its end") || strings.Contains(said, "…") || strings.Contains(said, "\\n") {
		t.Errorf("a long title is not said whole on one line: %s", said)
	}
	if !strings.HasSuffix(said, `, "Short"`) {
		t.Errorf("the titles are not each quoted, in order: %s", said)
	}
}
