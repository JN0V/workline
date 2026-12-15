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
var sizeWords = regexp.MustCompile(`(?i)\b(budget|estimate|size|lines)\b`)

// sizeStop is a point's words that ask a stop past a size: a size is an
// estimate to say and question, never a stop.
var sizeStop = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bstops? and asks?\b|\brather than deliver(ing)? the whole\b`),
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
// it is named; given one that asks the size questioned, none is.
func TestHeldOutSizeNeverAStop(t *testing.T) {
	for _, p := range []string{
		"Past the budget (about 200 lines), does the pull request stop and ask a person rather than deliver the whole?",
	} {
		if !asksSizeStop(p) {
			t.Errorf("a planted point asking a stop past a size was not named: %q", p)
		}
	}
	for _, p := range []string{
		"[size] Past the estimate (about 200 lines), does the pull request say its size and question it? Stopping or cutting code is not asked.",
	} {
		if asksSizeStop(p) {
			t.Errorf("a planted point asking the size questioned was named: %q", p)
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
