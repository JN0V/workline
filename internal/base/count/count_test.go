package count

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/verdict"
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
		{"n: {kind: pace, unit: x, range: [1, 5, 9], past: said}", map[string]any{"n": 5}, []string{"count n", "range", "nor [low]"}},
		{"n: {kind: indicator, unit: x, far: 1, past: said}", map[string]any{"n": 3}, []string{"count n", "far 1"}},
		{"n: {kind: indicator, unit: x, far: 0, past: said}", map[string]any{"n": 3}, []string{"count n", "far 0"}},
		{"n: {kind: indicator, unit: x, far: .nan, past: said}", map[string]any{"n": 3}, []string{"count n", "far NaN"}},
		{"n: {kind: indicator, unit: x, far: .inf, past: said}", map[string]any{"n": 3}, []string{"count n", "far +Inf"}},
		{"n: {kind: guard, unit: x}", map[string]any{"n": 3}, []string{"count n", "no past"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"m": 3}, []string{"count n", "not one of its settings"}},
		{"a.b: {kind: pace, unit: x, past: said}", map[string]any{"a": 3}, []string{"count a.b", "not one of its settings"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"n": "many"}, []string{"count n", "many", "not a whole number"}},
		{"n: {kind: pace, unit: x, past: said}", map[string]any{"n": 2.5}, []string{"count n", "2.5"}},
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

// Given a count declared from 1 to 20, a share from 1 to 100 percent and
// a count of 1 or more, When each is set below, at or above its range,
// Then each runs with its low below it, as set at an edge and above it,
// a share past 100 with 100; out of its range it is said once, its name
// in the same sentence for all.
func TestLoadSaysOutOfRangeAndRuns(t *testing.T) {
	d := decls(t, specsPerRun+
		"repeated-percent-weigh-at: {kind: indicator, unit: percent, range: [1, 100], past: weighed}\n"+
		"curator-removals: {kind: indicator, unit: tests, range: [1], past: said}\n")
	for _, c := range []struct {
		name string
		set  any
		run  int
		said string
	}{
		{"specs-per-run", 0, 1, "specs-per-run: 0 is out of its range, 1 to 20 specs; run with 1, the least it runs with"},
		{"specs-per-run", 1, 1, ""},
		{"specs-per-run", 20, 20, ""},
		{"specs-per-run", 30, 30, "specs-per-run: 30 is out of its range, 1 to 20 specs; run with 30, as set"},
		{"repeated-percent-weigh-at", 150.0, 100, "repeated-percent-weigh-at: 150 is out of its range, 1 to 100 percent; run with 100, a share being 100 percent at most"},
		{"repeated-percent-weigh-at", 100, 100, ""},
		{"curator-removals", 0, 1, "curator-removals: 0 is out of its range, 1 or more tests; run with 1, the least it runs with"},
		{"curator-removals", 5000, 5000, ""},
	} {
		settings := map[string]any{"specs-per-run": 5, "repeated-percent-weigh-at": 90, "curator-removals": 5}
		settings[c.name] = c.set
		s, err := Load(d, settings, 1, 1)
		if err != nil {
			t.Fatalf("%s %v: %v", c.name, c.set, err)
		}
		if v, _ := s.Int(c.name); v != c.run {
			t.Errorf("%s %v: runs with %d, want %d", c.name, c.set, v, c.run)
		}
		said := s.Said()
		switch {
		case c.said == "" && len(said) != 0:
			t.Errorf("%s %v: said %+v, want nothing", c.name, c.set, said)
		case c.said != "" && (len(said) != 1 || said[0] != verdict.Finding{Rule: Rule, Level: "warn", Where: c.name, Message: c.said}):
			t.Errorf("%s %v: said %+v, want %q", c.name, c.set, said, c.said)
		}
	}
	_, err := Load(d, map[string]any{"specs-per-run": "many", "repeated-percent-weigh-at": 90, "curator-removals": 5}, 1, 1)
	if err == nil || err.Error() != "count specs-per-run: its setting many is not a whole number" {
		t.Errorf("not a number: %v", err)
	}
}

// Given a count out of its range, nested, When its settings are written
// with the values counts run with, Then the value run with is there, and
// the settings given are left as they were.
func TestIntoWritesTheValuesRunWith(t *testing.T) {
	d := decls(t, specsPerRun+"budgets.doc-lines: {kind: indicator, unit: lines, range: [1, 900], past: said}\n")
	given := map[string]any{"specs-per-run": 0, "budgets": map[string]any{"doc-lines": -3, "other": 7}, "base": "main"}
	s, err := Load(d, given, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	out := s.Into(given)
	if out["specs-per-run"] != 1 || out["budgets"].(map[string]any)["doc-lines"] != 1 || out["budgets"].(map[string]any)["other"] != 7 || out["base"] != "main" {
		t.Errorf("written %v", out)
	}
	if given["specs-per-run"] != 0 || given["budgets"].(map[string]any)["doc-lines"] != -3 {
		t.Errorf("the settings given changed: %v", given)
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
	s, err = Load(d, map[string]any{"size-indicator-lines": 24000.0, "specs-per-run": 5.0}, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if said := s.Said(); len(said) != 1 || said[0].Message != "size-indicator-lines: 24000 is out of its range, 1 to 5000 lines, ×4 tiered; run with 24000, as set" {
		t.Errorf("past its range, tiered: %+v", said)
	}
	s, err = Load(d, map[string]any{"size-indicator-lines": 0.0, "specs-per-run": 5.0}, 1, 4)
	if v, _ := s.Int("size-indicator-lines"); err != nil || v != 4 {
		t.Errorf("below its range, tiered: %d, %v; want 4, its low tiered", v, err)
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

// Given settings holding a count, nested or not, one a project set to
// null and one never set, When each is asked for, Then only a value
// held is: null and unset hold none.
func TestHoldsOnlyAValueSet(t *testing.T) {
	settings := map[string]any{"specs-per-run": 5, "rounds": nil, "budgets": map[string]any{"doc-lines": 400}}
	for name, want := range map[string]bool{"specs-per-run": true, "budgets.doc-lines": true,
		"rounds": false, "findings-max": false, "budgets.code-lines": false, "specs-per-run.x": false} {
		if got := Holds(settings, name); got != want {
			t.Errorf("%s: holds %v, want %v", name, got, want)
		}
	}
}

const splitChildren = `split-children: {kind: indicator, unit: children, past: "the split kept, said with the agent's reason"}`

// Given a count of 6, its far the default 2, When 0, 6, 7, 12 and 13 are
// checked, Then 0 and 6 are within, no overrun, 7 and 12 past, 13 far
// past; with a far of 3, 13 is past.
func TestOverSaysHowFarPast(t *testing.T) {
	d := decls(t, splitChildren)["split-children"]
	for value, want := range map[int]Level{0: 0, 6: 0, 7: Past, 12: Past, 13: FarPast} {
		o, past := d.Over(6, value)
		if past != (want != 0) || o.Level != want {
			t.Errorf("%d against 6: level %d past %v, want level %d", value, o.Level, past, want)
		}
	}
	three := 3.0
	d.FarTimes = &three
	if o, _ := d.Over(6, 13); o.Level != Past {
		t.Errorf("far 3: 13 against 6 is level %d, want past", o.Level)
	}
}

// Given a count a project set to 0, or below, When any value is checked
// against it, Then none is past: 0 turns the count off.
func TestOverAtZeroIsOff(t *testing.T) {
	d := decls(t, splitChildren)["split-children"]
	for _, count := range []int{0, -1} {
		for _, value := range []int{0, 1, 1000} {
			if o, past := d.Over(count, value); past {
				t.Errorf("%d against %d: said %+v", value, count, o)
			}
		}
	}
}

// Given a count past, then far past, When each is said with the agent's
// reason, with none, with no agent, with nothing done but a question,
// and kept with a question after, Then each reads in one sentence: the
// name, the value and its unit, the count, what was done, then what the
// role asks.
func TestFindingSaysOneSentence(t *testing.T) {
	d := decls(t, splitChildren)["split-children"]
	d.Name = "split-children"
	for _, c := range []struct {
		value int
		of    string
		done  string
		asks  string
		want  string
	}{
		{7, "", Kept("Seven needs"), "", "split-children: 7 children, past about 6; kept, the agent's reason: Seven needs"},
		{7, "", Kept(" "), "", "split-children: 7 children, past about 6; kept, the agent gave no reason"},
		{13, "", Unweighed, "", "split-children: 13 children, far past about 6 (over 2 times it); kept, no agent weighed it"},
		{8, `in the part "Export"`, "", "", `split-children: 8 children in the part "Export", past about 6`},
		{7, "", "", "does its reader need them all?", "split-children: 7 children, past about 6; does its reader need them all?"},
		{7, "", Unweighed, "put to a judge", "split-children: 7 children, past about 6; kept, no agent weighed it; put to a judge"},
	} {
		o, _ := d.Over(6, c.value)
		o.Of = c.of
		f := o.Finding("split-size", "#9", c.done, c.asks)
		if f.Message != c.want || f.Rule != "split-size" || f.Where != "#9" || f.Level != "warn" {
			t.Errorf("said %+v\nwant message %q", f, c.want)
		}
	}
}

// A count far past is written for the line to ask, once a crossing
// Given an estimate of 200 lines, its far the default,
// When a change of 230 lines and one of 459 are checked against it,
// Then only the far one is written in out/counts.yaml: its name, what it
// measures, the value, its far, who set it and the agent's guess, said
// in the one sentence with who set it; read back as written.
func TestAskWritesAFarOverrunOnly(t *testing.T) {
	out := t.TempDir()
	d := Decl{Name: "estimate", Kind: Indicator, Unit: "non-test lines", Past: "said"}
	near, _ := d.Over(200, 230)
	far, _ := d.Over(200, 459)
	for _, o := range []Overrun{near, far} {
		if err := o.Ask(out, "the product owner", " the target was wider \n"); err != nil {
			t.Fatal(err)
		}
	}
	asked, err := AskedIn(out)
	if err != nil {
		t.Fatal(err)
	}
	want := Asked{Name: "estimate", Unit: "non-test lines", Count: 200, Value: 459, Far: 2, SetBy: "the product owner", Why: "the target was wider"}
	if len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %+v, want only %+v", asked, want)
	}
	if k := asked[0].Key(); k != "count:estimate:200" {
		t.Errorf("key %q, want the count and the value it was set to", k)
	}
	again := asked[0]
	again.Value = 612
	if again.Key() != asked[0].Key() {
		t.Errorf("key %q of another value counted, want %q: asked once on a count", again.Key(), asked[0].Key())
	}
	if s, w := asked[0].Said(), "estimate: 459 non-test lines, far past about 200 (over 2 times it); set by the product owner"; s != w {
		t.Errorf("said %q, want %q", s, w)
	}
	if none, err := AskedIn(t.TempDir()); err != nil || none != nil {
		t.Errorf("no file: %v, %v; want none, no error", none, err)
	}
}

// A count set elsewhere than in the settings reads with none
// Given a count whoever `set-by` names sets, an estimate in an issue's
// Scope, and no setting of that name,
// When the role's counts load,
// Then it reads, its declaration kept, no value run with; one a size
// tier would multiply does not read.
func TestLoadReadsACountSetElsewhere(t *testing.T) {
	ds := decls(t, "estimate: {kind: indicator, unit: lines, set-by: the product owner, past: said}\n")
	s, err := Load(ds, map[string]any{}, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Int("estimate"); ok {
		t.Errorf("estimate runs with %d, want no value: who set it gives it", v)
	}
	if ds["estimate"].SetBy != "the product owner" {
		t.Errorf("set-by %q, want the product owner", ds["estimate"].SetBy)
	}
	tiered := decls(t, "estimate: {kind: indicator, unit: lines, set-by: the product owner, tier: true, past: said}\n")
	if _, err := Load(tiered, map[string]any{}, 1, 1); err == nil || !strings.Contains(err.Error(), "set-by") {
		t.Errorf("err %v, want a tier on a count set elsewhere refused", err)
	}
}
