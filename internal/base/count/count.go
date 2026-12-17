// Package count reads the counts a role declares in its role.yaml
// (`counts:`): each one's kind, unit, range, far and tier, and its value
// from the role's settings, where a project sets it as it always did
// (docs/spec/role-contract.md, "Counts").
package count

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/base/verdict"
)

// Kind is what a count does to the role's work: how it reads, how often
// it acts, when it says it is past, or when it stops a loop.
type Kind string

// The kinds a count may be.
const (
	// Reading: how much the role reads at once; past it, it reads the
	// rest another way, in parts or from the repository.
	Reading Kind = "reading"
	// Pace: how much the role does in one run; the rest waits a run.
	Pace Kind = "pace"
	// Indicator: a target; past it, the role says so and works
	// differently, never stops on it alone.
	Indicator Kind = "indicator"
	// Guard: a liveness or spend bound; past it, the loop stops.
	Guard Kind = "guard"
)

// Kinds are the kinds a declaration may name, in the order they are said.
var Kinds = []Kind{Reading, Pace, Indicator, Guard}

// Rule is the finding a count set out of its range is said under, in
// the same words for every role.
const Rule = "setting-out-of-range"

// Share is the unit of a count that is a share: past 100, it runs with
// 100.
const Share = "percent"

// DefaultFar is how many times its value a count is far past when its
// declaration writes no `far`.
const DefaultFar = 2.0

// Decl is one count's declaration, under its settings key in `counts:`.
type Decl struct {
	Name string `yaml:"-"`
	Kind Kind   `yaml:"kind"`
	// Unit is what is counted: lines, specs, tokens.
	Unit string `yaml:"unit"`
	// Range is the values the count reads as meant, both ends in: [low,
	// high], or [low] alone, no high; none, any whole number.
	Range []int `yaml:"range"`
	// FarTimes is how many times the value a count is far past; nil,
	// unwritten, DefaultFar.
	FarTimes *float64 `yaml:"far"`
	// Tier: a size tier multiplies the count's value.
	Tier bool `yaml:"tier"`
	// Past is what the role does past the count, in a few words.
	Past string `yaml:"past"`
	// SetBy is who sets the count's value where it is no setting: the
	// product owner in an issue's Scope, the role's context.budget. Load
	// reads no setting for it; its value is given where it is checked
	// (Over), and its far past is asked of SetBy (Overrun.Ask). "" for a
	// setting, which the project sets.
	SetBy string `yaml:"set-by"`
}

// fields are the fields a declaration may write, as Decl names them.
var fields = func() []string {
	var out []string
	t := reflect.TypeFor[Decl]()
	for i := range t.NumField() {
		if tag := t.Field(i).Tag.Get("yaml"); tag != "-" {
			out = append(out, tag)
		}
	}
	return out
}()

// UnmarshalYAML reads a declaration, refusing a field none of fields: a
// misspelled `range`, `far` or `tier` would else read as unwritten.
func (d *Decl) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i]; !slices.Contains(fields, k.Value) {
				return fmt.Errorf("line %d: a count's field %q is none of %s", k.Line, k.Value, strings.Join(fields, ", "))
			}
		}
	}
	type plain Decl // its fields, not this method
	return n.Decode((*plain)(d))
}

// Far is the value past which the count is far past: Times the value.
func (d Decl) Far(value int) float64 {
	return d.Times() * float64(value)
}

// Times is how many times its value the count is far past: FarTimes,
// DefaultFar where it writes none.
func (d Decl) Times() float64 {
	if d.FarTimes != nil {
		return *d.FarTimes
	}
	return DefaultFar
}

// Set is a role's counts, each with the value it runs with.
type Set struct {
	decls  map[string]Decl
	values map[string]int
	said   []verdict.Finding
}

// Load reads decls against settings: each declaration must read (a kind
// of Kinds, a unit, a range from low to high, a far a finite number
// above 1, what the role does past it), its name a setting holding a
// whole number, but for one whoever SetBy names sets, none read here; a
// nested setting is named dotted, `budgets.doc-lines`.
// A value out of its range is said (Said) and run with: below it, its
// low; a share past 100, 100; above it, as set. A size tier multiplies
// each count with `tier`: apply is the factor settings are still to be
// multiplied by, applied the one they already carry, as in/settings.json
// does (the factor the engine gave the run). The range bounds a count
// before any tier.
func Load(decls map[string]Decl, settings map[string]any, apply, applied int) (Set, error) {
	apply, applied = max(apply, 1), max(applied, 1)
	s := Set{decls: map[string]Decl{}, values: map[string]int{}}
	names := make([]string, 0, len(decls))
	for name := range decls {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		d := decls[name]
		d.Name = name
		if err := d.check(); err != nil {
			return Set{}, fmt.Errorf("count %s: %w", name, err)
		}
		if d.SetBy != "" {
			continue // no setting: its value is given where it is checked
		}
		v, err := value(settings, name)
		if err != nil {
			return Set{}, fmt.Errorf("count %s: %w", name, err)
		}
		times := 1
		if d.Tier {
			times = applied
		}
		v, said := d.inRange(v, times)
		if said != "" {
			s.said = append(s.said, verdict.Finding{Rule: Rule, Level: "warn", Where: name, Message: said})
		}
		if d.Tier {
			v *= apply
		}
		s.decls[name], s.values[name] = d, v
	}
	return s, nil
}

// inRange is the value a count runs with, set the value set, a tier of
// times already in it, and what is said of it out of its range, which
// bounds the value before its tier: "" within it.
func (d Decl) inRange(set, times int) (int, string) {
	if len(d.Range) == 0 {
		return set, ""
	}
	bounds := fmt.Sprintf("%d or more", d.Range[0])
	high, bounded := 0, len(d.Range) == 2
	if bounded {
		bounds, high = fmt.Sprintf("%d to %d", d.Range[0], d.Range[1]), d.Range[1]*times
	}
	run, with := set, ""
	switch low := d.Range[0] * times; {
	case set < low:
		run, with = low, fmt.Sprintf("%d, the least it runs with", low)
	case d.Unit == Share && set > 100:
		run, with = 100, "100, a share being 100 percent at most"
	case bounded && set > high:
		with = fmt.Sprintf("%d, as set", set)
	default:
		return set, ""
	}
	bounds += " " + d.Unit
	if times > 1 {
		bounds += fmt.Sprintf(", ×%d tiered", times)
	}
	return run, fmt.Sprintf("%s: %d is out of its range, %s; run with %s", d.Name, set, bounds, with)
}

// check says why a declaration does not read.
func (d Decl) check() error {
	switch {
	case !slices.Contains(Kinds, d.Kind):
		said := make([]string, len(Kinds))
		for i, k := range Kinds {
			said[i] = string(k)
		}
		return fmt.Errorf("kind %q is none of %s", d.Kind, strings.Join(said, ", "))
	case strings.TrimSpace(d.Unit) == "":
		return fmt.Errorf("no unit: say what it counts")
	case len(d.Range) > 2 || len(d.Range) == 2 && d.Range[0] > d.Range[1]:
		return fmt.Errorf("range %v is not [low, high], low at most high, nor [low]", d.Range)
	case d.FarTimes != nil && (!(*d.FarTimes > 1) || math.IsInf(*d.FarTimes, 1)): // NaN is not above 1
		return fmt.Errorf("far %v is not a finite number above 1: far past is past the value", *d.FarTimes)
	case strings.TrimSpace(d.Past) == "":
		return fmt.Errorf("no past: say what the role does past it")
	case d.SetBy != "" && d.Tier:
		return fmt.Errorf("tier, and set-by %q: a size tier multiplies a setting, not a value set elsewhere", d.SetBy)
	}
	return nil
}

// Holds says whether settings hold a value at the dotted name: a key a
// project set to null, removed, holds none.
func Holds(settings map[string]any, name string) bool {
	at, ok := lookup(settings, name)
	return ok && at != nil
}

// lookup is what settings hold at the dotted name; false where they hold
// no such key.
func lookup(settings map[string]any, name string) (any, bool) {
	var at any = settings
	for _, key := range strings.Split(name, ".") {
		m, ok := at.(map[string]any)
		if !ok {
			return nil, false
		}
		if at, ok = m[key]; !ok {
			return nil, false
		}
	}
	return at, true
}

// value is the whole number at the dotted name in settings.
func value(settings map[string]any, name string) (int, error) {
	at, ok := lookup(settings, name)
	if !ok {
		return 0, fmt.Errorf("not one of its settings")
	}
	switch v := at.(type) {
	case int:
		return v, nil
	case float64: // read from in/settings.json
		if v == math.Trunc(v) && math.Abs(v) < 1<<53 { // a float's whole numbers
			return int(v), nil
		}
	}
	return 0, fmt.Errorf("its setting %v is not a whole number", at)
}

// Int is the value the count named runs with, tiered; false for a name
// the role does not declare.
func (s Set) Int(name string) (int, bool) {
	v, ok := s.values[name]
	return v, ok
}

// Said is what is said of the counts out of their range, one finding
// each, in the order of their names.
func (s Set) Said() []verdict.Finding {
	return slices.Clone(s.said)
}

// Into is settings with each count at the value it runs with, the maps
// on its way copied: settings itself is left as it is.
func (s Set) Into(settings map[string]any) map[string]any {
	out := maps.Clone(settings)
	for name, v := range s.values {
		at, keys := out, strings.Split(name, ".")
		for _, key := range keys[:len(keys)-1] {
			m := maps.Clone(at[key].(map[string]any)) // Load read a map there
			at[key], at = m, m
		}
		at[keys[len(keys)-1]] = v
	}
	return out
}

// Level is how far past the count it is checked against a value is.
type Level int

// The levels an overrun may be at (Decl.Over): a value within its count
// is no overrun.
const (
	// Past: above the count; said, the role works differently.
	Past Level = iota + 1
	// FarPast: above the count's far (Decl.Far); said as far past.
	FarPast
)

// Overrun is a value past the count it runs with (Decl.Over).
type Overrun struct {
	Decl         Decl
	Count, Value int
	Level        Level
	// Of says what was counted where a finding's where does not: a
	// title, a part; written after the unit ("in the part \"Export\"").
	Of string
}

// Over is value checked against count, the value the count runs with:
// the overrun and true above it, past, or far past above Far(count);
// false at count or under, and for a count of 0 or less, which a project
// sets to turn it off.
func (d Decl) Over(count, value int) (Overrun, bool) {
	o := Overrun{Decl: d, Count: count, Value: value}
	switch {
	case count <= 0 || value <= count:
		return Overrun{}, false
	case float64(value) > d.Far(count):
		o.Level = FarPast
	default:
		o.Level = Past
	}
	return o, true
}

// Unweighed is what is said after an overrun no agent weighed: the act
// or the text is kept as it is (Overrun.Finding's done).
const Unweighed = "kept, no agent weighed it"

// Kept is what is said after an overrun an agent weighed and kept, why
// the reason it gave (Overrun.Finding's done).
func Kept(why string) string {
	if why = strings.TrimSpace(why); why == "" {
		return "kept, the agent gave no reason"
	}
	return "kept, the agent's reason: " + why
}

// Finding is the overrun said under rule at where, a warning, in one
// sentence for every role: the count's name, the value and its unit,
// past or far past the count, then what was done of it, done (Kept or
// Unweighed; "" where nothing is kept, a doc past its budget), then what
// the role asks or does of it, asks, each after a semicolon. A role
// keeps its own rule name, which a project's enforcement names.
func (o Overrun) Finding(rule, where, done, asks string) verdict.Finding {
	value := fmt.Sprint(o.Value)
	if o.Decl.Unit != "" {
		value += " " + o.Decl.Unit
	}
	if o.Of != "" {
		value += " " + o.Of
	}
	past := fmt.Sprintf("past about %d", o.Count)
	if o.Level == FarPast {
		past = fmt.Sprintf("far past about %d (over %s times it)", o.Count, strconv.FormatFloat(o.Decl.Times(), 'f', -1, 64))
	}
	msg := fmt.Sprintf("%s: %s, %s", o.Decl.Name, value, past)
	for _, then := range []string{done, asks} {
		if then != "" {
			msg += "; " + then
		}
	}
	return verdict.Finding{Rule: rule, Level: "warn", Where: where, Message: msg}
}

// AskedFile, in a run's out/ folder, lists the counts the run passed
// far, each for the line to ask of who set it once the run ends: was the
// target misread, or the count wrong (docs/spec/role-contract.md,
// "Counts").
const AskedFile = "counts.yaml"

// Asked is a count far past, as AskedFile keeps it: the count's name,
// what it measures, its value and the value counted, its far, who set
// it, and the agent's own guess of why.
type Asked struct {
	Name  string  `yaml:"name" json:"name"`
	Unit  string  `yaml:"unit,omitempty" json:"unit,omitempty"`
	Of    string  `yaml:"of,omitempty" json:"of,omitempty"`
	Count int     `yaml:"count" json:"count"`
	Value int     `yaml:"value" json:"value"`
	Far   float64 `yaml:"far" json:"far"`
	SetBy string  `yaml:"set-by" json:"set-by"`
	Why   string  `yaml:"why,omitempty" json:"why,omitempty"`
}

// Ask adds o to AskedFile in out, a run's out/ folder, when it is far
// past: setBy, who set the count, its declaration's SetBy when ""; why,
// the agent's own guess, "" for none. An overrun only past is said,
// never asked: nothing written.
func (o Overrun) Ask(out, setBy, why string) error {
	if o.Level != FarPast {
		return nil
	}
	file := filepath.Join(out, AskedFile)
	asked, err := AskedIn(out)
	if err != nil {
		return err
	}
	asked = append(asked, Asked{Name: o.Decl.Name, Unit: o.Decl.Unit, Of: o.Of, Count: o.Count, Value: o.Value, Far: o.Decl.Times(),
		SetBy: cmp.Or(setBy, o.Decl.SetBy), Why: strings.TrimSpace(why)})
	data, err := yaml.Marshal(asked)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// AskedIn is what AskedFile in out lists; none when there is no file.
func AskedIn(out string) ([]Asked, error) {
	data, err := os.ReadFile(filepath.Join(out, AskedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var asked []Asked
	if err := yaml.Unmarshal(data, &asked); err != nil {
		return nil, fmt.Errorf("%s: %w", AskedFile, err)
	}
	return asked, nil
}

// Key is what a's question is asked once on: the count and the value it
// was set to, never the value counted, which moves with every run (a
// spec's tokens at each edit): a new question only once the count is set
// again, an estimate re-planned.
func (a Asked) Key() string {
	return fmt.Sprintf("count:%s:%d", a.Name, a.Count)
}

// Said is a in the one sentence every overrun is said in
// (Overrun.Finding), with who set the count.
func (a Asked) Said() string {
	far := a.Far
	o := Overrun{Decl: Decl{Name: a.Name, Unit: a.Unit, FarTimes: &far}, Count: a.Count, Value: a.Value, Level: FarPast, Of: a.Of}
	by := ""
	if a.SetBy != "" {
		by = "set by " + a.SetBy
	}
	return o.Finding("", "", "", by).Message
}
