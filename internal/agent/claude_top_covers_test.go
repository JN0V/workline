package agent

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Top-level covers
// Given an answer with a top-level `covers:` block holding the scenario
// and its tests, alone or before or after the answer's other items (a
// patch, a note), written as a mapping or as a one-entry list, bare or
// in a code fence,
// When the answer is read,
// Then it is repaired or accepted as one `- covers:` item holding the
// scenario and its tests, the other items kept whole, never refused for
// holding two kinds.
func TestProposalsFromTopLevelCovers(t *testing.T) {
	const patch = "- patch: |\n    --- /dev/null\n    +++ b/t/a_test.sh\n    @@ -0,0 +1 @@\n    +echo a\n"
	const note = "- note: done\n"
	const mapping = "covers:\n  scenario: Two by three\n  tests: [CalcTest.twoByThree]\n"
	const list = "covers:\n- scenario: Two by three\n  tests: [CalcTest.twoByThree]\n"
	for _, c := range []struct {
		name, answer string
		items        int
	}{
		{"a mapping", mapping, 1},
		{"a one-entry list", list, 1},
		{"fenced, a mapping", "```yaml\n" + mapping + "```\n", 1},
		{"fenced, a list", "```yaml\n" + list + "```\n", 1},
		{"a mapping after a patch and a note", patch + note + mapping, 3},
		{"a list after a patch and a note", patch + note + list, 3},
		{"a mapping before a patch and a note", mapping + patch + note, 3},
		{"a mapping between a patch and a note", patch + mapping + note, 3},
	} {
		out, _, err := proposalsFrom(c.answer, "patch", "note", "covers")
		if err != nil {
			t.Errorf("%s: refused: %v", c.name, err)
			continue
		}
		var items []map[string]any
		if err := yaml.Unmarshal(out, &items); err != nil {
			t.Errorf("%s: the answer read is no list: %v\n%s", c.name, err, out)
			continue
		}
		if len(items) != c.items {
			t.Errorf("%s: read as %d items, want %d: %v", c.name, len(items), c.items, items)
			continue
		}
		covers, patches, notes := 0, 0, 0
		for _, it := range items {
			if len(it) != 1 {
				t.Errorf("%s: an item holds %d kinds, want one: %v", c.name, len(it), it)
				continue
			}
			for kind, v := range it {
				switch kind {
				case "covers":
					covers++
					entry := v
					if l, ok := entry.([]any); ok && len(l) == 1 {
						entry = l[0]
					}
					m, ok := entry.(map[string]any)
					if !ok || m["scenario"] != "Two by three" {
						t.Errorf("%s: covers = %v, want the scenario Two by three", c.name, v)
						continue
					}
					tests, _ := m["tests"].([]any)
					if len(tests) != 1 || tests[0] != "CalcTest.twoByThree" {
						t.Errorf("%s: covers.tests = %v, want [CalcTest.twoByThree]", c.name, m["tests"])
					}
				case "patch":
					patches++
					if s, _ := v.(string); !strings.HasPrefix(s, "--- /dev/null\n+++ b/t/a_test.sh\n") || !strings.Contains(s, "+echo a") {
						t.Errorf("%s: the patch is not kept whole: %q", c.name, v)
					}
				case "note":
					notes++
					if v != "done" {
						t.Errorf("%s: the note is %v, want done", c.name, v)
					}
				default:
					t.Errorf("%s: an item of kind %s, want patch, note or covers", c.name, kind)
				}
			}
		}
		wantOthers := 0
		if c.items == 3 {
			wantOthers = 1
		}
		if covers != 1 || patches != wantOthers || notes != wantOthers {
			t.Errorf("%s: %d covers, %d patch, %d note items, want 1, %d, %d", c.name, covers, patches, notes, wantOthers, wantOthers)
		}
	}
}
