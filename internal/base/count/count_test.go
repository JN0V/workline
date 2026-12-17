package count

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// decls reads a `counts:` block as a role.yaml writes it.
func decls(t *testing.T, body string) map[string]Decl {
	t.Helper()
	var d map[string]Decl
	if err := yaml.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

const specsPerRun = "specs-per-run: {kind: pace, unit: specs, range: [1, 20], past: the rest waits a run}\n"

// Given the reviewer's specs-per-run of kind pace, unit specs, range 1
// to 20, When it is loaded, Then it is read with its kind, unit and
// range, and its value from the settings.
func TestLoadReadsADeclaration(t *testing.T) {
	s, err := Load(decls(t, specsPerRun), map[string]any{"specs-per-run": 5}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.decls["specs-per-run"]
	if !ok || d.Name != "specs-per-run" || d.Kind != Pace || d.Unit != "specs" || len(d.Range) != 2 || d.Range[0] != 1 || d.Range[1] != 20 {
		t.Errorf("read as %+v, %v", d, ok)
	}
	if v, ok := s.Int("specs-per-run"); !ok || v != 5 {
		t.Errorf("its value is %d, %v; want 5", v, ok)
	}
	if _, ok := s.Int("findings-max"); ok {
		t.Error("a count not declared is read")
	}
}

// Given a count whose settings are read from in/settings.json, When it
// is loaded, Then a whole float reads as its number.
func TestLoadReadsAWholeFloat(t *testing.T) {
	s, err := Load(decls(t, specsPerRun), map[string]any{"specs-per-run": 7.0}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int("specs-per-run"); v != 7 {
		t.Errorf("read %d, want 7", v)
	}
}

// Given a nested setting, When its count is named dotted, Then its value
// is read.
func TestLoadReadsADottedName(t *testing.T) {
	d := decls(t, "budgets.doc-lines: {kind: indicator, unit: lines, past: said and weighed}\n")
	s, err := Load(d, map[string]any{"budgets": map[string]any{"doc-lines": 400}}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int("budgets.doc-lines"); v != 400 {
		t.Errorf("read %d, want 400", v)
	}
}

// Given an indicator with no far written, When it is read, Then its far
// is 2 times the value; a far written is its own.
func TestFarDefaultsToTwice(t *testing.T) {
	d := decls(t, "a: {kind: indicator, unit: children, past: said}\nb: {kind: indicator, unit: lines, far: 1.5, past: said}\n")
	if got := d["a"].Far(6); got != 12 {
		t.Errorf("default far of 6 is %v, want 12", got)
	}
	if got := d["b"].Far(200); got != 300 {
		t.Errorf("far 1.5 of 200 is %v, want 300", got)
	}
}

// Given declarations that do not read, When they are loaded, Then each
// is refused, the count and the reason named.
func TestLoadRefusesWhatDoesNotRead(t *testing.T) {
	for _, c := range []struct {
		decl     string
		settings map[string]any
		want     []string
	}{
		{"n: {kind: size, unit: lines, past: said}", map[string]any{"n": 3}, []string{"count n", `"size"`, "reading, pace, indicator, guard"}},
		{"n: {kind: pace, past: said}", map[string]any{"n": 3}, []string{"count n", "no unit"}},
		{"n: {kind: pace, unit: x, range: [5, 1], past: said}", map[string]any{"n": 3}, []string{"count n", "range"}},
		{"n: {kind: pace, unit: x, range: [5], past: said}", map[string]any{"n": 5}, []string{"count n", "range"}},
		{"n: {kind: indicator, unit: x, far: 1, past: said}", map[string]any{"n": 3}, []string{"count n", "far 1"}},
		{"n: {kind: indicator, unit: x, far: 0, past: said}", map[string]any{"n": 3}, []string{"count n", "far 0"}},
		{"n: {kind: indicator, unit: x, far: .nan, past: said}", map[string]any{"n": 3}, []string{"count n", "far NaN"}},
		{"n: {kind: indicator, unit: x, far: .inf, past: said}", map[string]any{"n": 3}, []string{"count n", "far +Inf"}},
		{"n: {kind: guard, unit: x}", map[string]any{"n": 3}, []string{"count n", "no past"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"m": 3}, []string{"count n", "not one of its settings"}},
		{"a.b: {kind: pace, unit: x, past: said}", map[string]any{"a": 3}, []string{"count a.b", "not one of its settings"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"n": "many"}, []string{"count n", "many", "not a whole number"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"n": 2.5}, []string{"count n", "2.5"}},
		{"n: {kind: pace, unit: x, range: [1, 20], past: said}", map[string]any{"n": 30}, []string{"count n", "30", "1 to 20"}},
	} {
		_, err := Load(decls(t, c.decl), c.settings, 1, 1)
		if err == nil {
			t.Errorf("%s with %v: loaded", c.decl, c.settings)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not say %q", c.decl, err, w)
			}
		}
	}
}

// Given a declaration with a field misspelled, When it is read, Then it
// is refused, the field, its line and the fields allowed named, never
// read as no range.
func TestDeclRefusesAnUnknownField(t *testing.T) {
	var d map[string]Decl
	err := yaml.Unmarshal([]byte("n:\n  kind: pace\n  unit: x\n  rnage: [1, 2]\n  past: said\n"), &d)
	if err == nil || !strings.Contains(err.Error(), `line 4: a count's field "rnage" is none of kind, unit, range, far, tier, past`) {
		t.Errorf("a misspelled range: %v", err)
	}
}

// Given a count at either end of its range, When it is loaded, Then it
// reads.
func TestLoadTakesTheRangeEnds(t *testing.T) {
	for _, v := range []int{1, 20} {
		if _, err := Load(decls(t, specsPerRun), map[string]any{"specs-per-run": v}, 1, 1); err != nil {
			t.Errorf("%d: %v", v, err)
		}
	}
}

// Given a size tier of 4, When counts are loaded, Then a count with
// `tier` is multiplied, after its range is read, and one without is not.
func TestLoadAppliesTheTier(t *testing.T) {
	d := decls(t, "size-indicator-lines: {kind: reading, unit: lines, range: [1, 5000], tier: true, past: the rest named}\n"+specsPerRun)
	s, err := Load(d, map[string]any{"size-indicator-lines": 1500, "specs-per-run": 5}, 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int("size-indicator-lines"); v != 6000 {
		t.Errorf("tiered %d, want 6000", v)
	}
	if v, _ := s.Int("specs-per-run"); v != 5 {
		t.Errorf("untiered %d, want 5", v)
	}
}

// Given settings a size tier of 4 already multiplied, as
// in/settings.json holds them, When counts are loaded with that factor
// applied, Then a count with `tier` is read as tiered and its range
// bounds it before the tier; one without is read as it is.
func TestLoadReadsSettingsAlreadyTiered(t *testing.T) {
	d := decls(t, "size-indicator-lines: {kind: reading, unit: lines, range: [1, 5000], tier: true, past: the rest named}\n"+specsPerRun)
	s, err := Load(d, map[string]any{"size-indicator-lines": 6000.0, "specs-per-run": 5.0}, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Int("size-indicator-lines"); v != 6000 {
		t.Errorf("tiered %d, want 6000", v)
	}
	if v, _ := s.Int("specs-per-run"); v != 5 {
		t.Errorf("untiered %d, want 5", v)
	}
	_, err = Load(d, map[string]any{"size-indicator-lines": 24000.0, "specs-per-run": 5.0}, 1, 4)
	if err == nil || !strings.Contains(err.Error(), "24000, tiered by 4, out of its range 1 to 5000") {
		t.Errorf("past its range, tiered: %v", err)
	}
}

// Given a role that declares no count, When it is loaded, Then the set
// is empty.
func TestLoadNoCounts(t *testing.T) {
	s, err := Load(nil, map[string]any{"specs-per-run": 5}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Int("specs-per-run"); ok {
		t.Error("a setting not declared is read as a count")
	}
}
