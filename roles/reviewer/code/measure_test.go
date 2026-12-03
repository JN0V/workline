package reviewer

import (
	"strings"
	"testing"
)

// A change to the line's own mechanics is measured before and after
// (#2530): the measure its merge request names reaches the intent lens;
// one naming none is told so.
func TestCodeMeasure(t *testing.T) {
	body := "Closes #4\n\n## Measure\n\nA change to the line's own mechanics: the one measure it should move.\n\n- runs a day: 2535, down\n\n## Verification\n\n- proven\n"
	if got := measureListed(body); got != "- runs a day: 2535, down" {
		t.Errorf("measureListed = %q", got)
	}
	if got := measureListed("Closes #4\n\n## Verification\n\n- proven\n"); got != "" {
		t.Errorf("a body with no Measure heading lists %q", got)
	}
	if s := codeMeasure("- runs a day: 2535, down"); !strings.Contains(s, "names, under `## Measure`:\n\n- runs a day: 2535, down") || strings.Contains(s, "Its pull request names no measure") {
		t.Errorf("the measure named is not given:\n%s", s)
	}
	if s := codeMeasure(""); !strings.Contains(s, "Its pull request names no measure") {
		t.Errorf("a pull request naming none is not told so:\n%s", s)
	}
}
