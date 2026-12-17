// Package count reads the counts a role declares in its role.yaml
// (`counts:`): each one's kind, unit, range, far and tier, and its value
// from the role's settings, where a project sets it as it always did
// (docs/spec/role-contract.md, "Counts").
package count

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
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

// DefaultFar is how many times its value a count is far past when its
// declaration writes no `far`.
const DefaultFar = 2.0

// Decl is one count's declaration, under its settings key in `counts:`.
type Decl struct {
	Name string `yaml:"-"`
	Kind Kind   `yaml:"kind"`
	// Unit is what is counted: lines, specs, tokens.
	Unit string `yaml:"unit"`
	// Range is the values the count reads as meant, both ends in; none,
	// any whole number.
	Range []int `yaml:"range"`
	// FarTimes is how many times the value a count is far past; nil,
	// unwritten, DefaultFar.
	FarTimes *float64 `yaml:"far"`
	// Tier: a size tier multiplies the count's value.
	Tier bool `yaml:"tier"`
	// Past is what the role does past the count, in a few words.
	Past string `yaml:"past"`
}

// Far is the value past which the count is far past: FarTimes the value.
func (d Decl) Far(value int) float64 {
	t := DefaultFar
	if d.FarTimes != nil {
		t = *d.FarTimes
	}
	return t * float64(value)
}

// In says whether value is within the count's range.
func (d Decl) In(value int) bool {
	return len(d.Range) == 0 || (value >= d.Range[0] && value <= d.Range[1])
}

// Set is a role's counts, each with its value.
type Set struct {
	decls  map[string]Decl
	values map[string]int
}

// Load reads decls against settings: each declaration must read (a kind
// of Kinds, a unit, a range from low to high, a far a finite number
// above 1, what the role does past it), its name a setting holding a
// whole number within its range; a nested setting is named dotted, `budgets.doc-lines`. factor is
// the size tier not yet applied to settings: it multiplies each count
// with `tier`, after its range is read; settings a tier already
// multiplied are read with 1.
func Load(decls map[string]Decl, settings map[string]any, factor int) (Set, error) {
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
		v, err := value(settings, name)
		if err != nil {
			return Set{}, fmt.Errorf("count %s: %w", name, err)
		}
		if !d.In(v) {
			return Set{}, fmt.Errorf("count %s: its setting is %d, out of its range %d to %d", name, v, d.Range[0], d.Range[1])
		}
		if d.Tier && factor > 1 {
			v *= factor
		}
		s.decls[name], s.values[name] = d, v
	}
	return s, nil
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
	case len(d.Range) != 0 && (len(d.Range) != 2 || d.Range[0] > d.Range[1]):
		return fmt.Errorf("range %v is not [low, high], low at most high", d.Range)
	case d.FarTimes != nil && (!(*d.FarTimes > 1) || math.IsInf(*d.FarTimes, 1)): // NaN is not above 1
		return fmt.Errorf("far %v is not a finite number above 1: far past is past the value", *d.FarTimes)
	case strings.TrimSpace(d.Past) == "":
		return fmt.Errorf("no past: say what the role does past it")
	}
	return nil
}

// value is the whole number at the dotted name in settings.
func value(settings map[string]any, name string) (int, error) {
	var at any = settings
	for _, key := range strings.Split(name, ".") {
		m, ok := at.(map[string]any)
		if !ok {
			return 0, fmt.Errorf("not one of its settings")
		}
		if at, ok = m[key]; !ok {
			return 0, fmt.Errorf("not one of its settings")
		}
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

// Int is the value of the count named, as set and tiered; false for a
// name the role does not declare.
func (s Set) Int(name string) (int, bool) {
	v, ok := s.values[name]
	return v, ok
}
