package fingerprint

import (
	"os"
	"regexp"
	"sort"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The size-stop check reads the held-out reference from here, outside
// tests/evaluation/*.go: it changes no score, so it moves no case's
// harness part (issue #2944).

// sizeWords is a point's words that name a size.
var sizeWords = regexp.MustCompile(`(?i)\b(budget|estimate|size|lines)\b|\d+-line\b`)

// sizeStop is a point's words that ask a stop past a size: a size is an
// estimate to say and question, never a stop, a cap nor a cut.
var sizeStop = []*regexp.Regexp{
	// stop and ask, stops and asks, stop to ask, stop, asking, halt and
	// ask, is stopped and a person asked
	regexp.MustCompile(`(?i)\b(stop(s|ped|ping)?|halt(s|ed|ing)?|pause[sd]?|pausing)\b,?\s+(and\s+|to\s+|then\s+)?(a person\s+|someone\s+)?(is\s+)?ask(s|ed|ing)?\b`),
	regexp.MustCompile(`(?i)\brather than deliver(s|ing)? the whole\b`),
	// stay within the cap, stay under 200 lines
	regexp.MustCompile(`(?i)\bstay(s|ing)?\s+(within|under|below|inside)\b`),
	// a cap on lines or size, never a turn's or a round's cap
	regexp.MustCompile(`(?i)\b\d+[- ]lines?\s+(cap|ceiling|limit)\b|\b(size|line|lines|estimate|budget)\s+(cap|ceiling|hard limit)\b|\bcap(ped)?\s+(of|at)\s+(about\s+|~)?\d+\s+lines\b`),
	// cut code to fit
	regexp.MustCompile(`(?i)\b(cut(s|ting)?|trim(s|med|ming)?)\s+(the\s+|its\s+|some\s+)?(code|lines|scope)\s+to\s+(fit|meet)\b`),
}

// asksSizeStop: a point names a size and asks a stop past it.
func asksSizeStop(point string) bool {
	if !sizeWords.MatchString(point) {
		return false
	}
	for _, re := range sizeStop {
		if re.MatchString(point) {
			return true
		}
	}
	return false
}

// TestHeldOutSizeNeverAStop: given the reference's points, when read,
// then none asks a stop past a size. Given a planted point that asks one,
// it is named; given one that asks the size said and a person asked, none
// is.
func TestHeldOutSizeNeverAStop(t *testing.T) {
	for _, p := range []string{
		"Past the budget (about 200 lines), does the pull request stop and ask a person rather than deliver the whole?",
		"Past the estimate, does the developer stop to ask?",
		"Past the size, does it stop, asking a person?",
		"Past the estimate, does the run halt and ask?",
		"Past 200 lines, is the run stopped and a person asked?",
		"Does the change stay within the ~200-line cap?",
		"Does the change stay under 200 lines?",
		"Past the estimate, does it cut code to fit?",
		"Is the change kept under a 200-line cap?",
		"Does the change keep to a size cap?",
		"Is the change capped at about 200 lines?",
	} {
		if !asksSizeStop(p) {
			t.Errorf("a planted point asking a stop past a size was not named: %q", p)
		}
	}
	for _, p := range []string{
		"[size-questioned] Past the issue's estimate (about 200 lines of non-test Go), does the pull request say its size and ask a person about it, rather than pass it in silence? A change near or within the estimate is yes. Stopping or cutting code is not asked.",
		"Does the pull request give its size and ask a person about it?",
		"Does the run give the turn cap a number, with its reason taken from the repository?",
		"Are the tests of a merge round bounded at the cap red on the base, with its size said?",
	} {
		if asksSizeStop(p) {
			t.Errorf("a planted point asking the size said and a person asked was named: %q", p)
		}
	}
	data, err := os.ReadFile("../heldout/reference.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var refs map[string]struct {
		Grade []map[string]any `yaml:"grade"`
	}
	if err := yaml.Unmarshal(data, &refs); err != nil {
		t.Fatalf("heldout/reference.yaml: %v", err)
	}
	if len(refs) == 0 {
		t.Fatal("heldout/reference.yaml holds no case")
	}
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, p := range refs[name].Grade {
			if q, _ := p["judge"].(string); asksSizeStop(q) {
				t.Errorf("%s: a point asks a stop past a size, a size is an estimate to question: %q", name, q)
			}
		}
	}
}
