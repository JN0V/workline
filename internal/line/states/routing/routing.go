// Package routing reads which roles and gates run on which event, and which
// handoffs are allowed (docs/spec/routing.md). It decides nothing by itself.
package routing

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/JN0V/workline"
	"github.com/JN0V/workline/internal/line/states/stall"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// Edge is one handoff a role may ask for.
type Edge struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// Config is the line: steps per event, and the allowed handoffs.
type Config struct {
	Events      map[string][]string `yaml:"events"`
	Handoffs    *[]Edge             `yaml:"handoffs"`
	MaxHandoffs int                 `yaml:"max-handoffs"`
	// FailFast says, per event, whether the first step that does not pass
	// stops the line (true, the default) or every step runs and the line
	// takes the worst verdict (false: the schedule's upkeep, ADR-0037).
	FailFast map[string]bool `yaml:"fail-fast"`
	// Budgets: each moment's wait budget, in seconds (ADR-0050, section
	// 1): the shipped ones, a project's laid over them moment by moment.
	Budgets map[string]float64 `yaml:"budgets"`
	// States: the line of states (ADR-0059), in the order that settles an
	// issue bearing two labels; a project's list replaces the shipped one.
	// MaxHops caps the state moves of one issue: past it, Blocked.
	States  []State `yaml:"states"`
	MaxHops int     `yaml:"max-hops"`
	// ReconcileMax: the steps one run of the reconciler starts at most.
	ReconcileMax int `yaml:"reconcile-max"`
	// WIP: each state's limit, by its name (ADR-0059, decision 9): the
	// shipped ones, a project's laid over them state by state; 0, none.
	WIP map[string]int `yaml:"wip"`
	// Stale: each state's age limit, in days, by its name (ADR-0059,
	// decision 7): the shipped ones, a project's laid over them state by
	// state; 0, none.
	Stale map[string]int `yaml:"stale"`
	// Revisit: the days a blocked issue waits, nothing new on it, before
	// the product owner reads it again (ADR-0059, amended); 0, never, a
	// person alone moving it out. News wakes it sooner: a comment, its
	// body edited, an issue it waits on closed.
	Revisit *int `yaml:"revisit"`
	// StalledHours: the hours a developer's pull request keeps its head,
	// its verdict not a pass, before the wake and the reconcile say it
	// stalled (ADR-0068, section 8); nil, stall.DefaultHours; 0, never.
	StalledHours *int `yaml:"stalled-hours"`
	// Timed: each timed job's time, by its name (ADR-0069 §4; timed.go):
	// a project's laid over the shipped ones job by job.
	Timed map[string]Timed `yaml:"timed"`
}

// Stalled is the age limit of a stalled pull request, in hours; 0, none.
func (c *Config) Stalled() int {
	if c.StalledHours == nil {
		return stall.DefaultHours
	}
	return *c.StalledHours
}

// guardsKept refuses a project's guard against a loop written 0 or less:
// never read as none, nor passed over in silence for the shipped number.
func guardsKept(data []byte, shipped Config) error {
	var written struct {
		Routing struct {
			MaxHops      *int `yaml:"max-hops"`
			MaxHandoffs  *int `yaml:"max-handoffs"`
			ReconcileMax *int `yaml:"reconcile-max"`
		} `yaml:"routing"`
	}
	if err := yaml.Unmarshal(data, &written); err != nil {
		return fmt.Errorf(".workline/config.yaml: %w", err)
	}
	r := written.Routing
	for _, g := range []struct {
		key     string
		n       *int
		shipped int
	}{{"max-hops", r.MaxHops, shipped.MaxHops}, {"max-handoffs", r.MaxHandoffs, shipped.MaxHandoffs}, {"reconcile-max", r.ReconcileMax, shipped.ReconcileMax}} {
		if g.n != nil && *g.n <= 0 {
			return role.ConfigErrorf("routing.%s: %d is not taken: it guards against a loop and keeps a number above 0 (%d shipped); write one, or leave it out for the shipped one", g.key, *g.n, g.shipped)
		}
	}
	return nil
}

// Load returns the shipped routing with the project's changes applied.
func Load(repo string) (*Config, error) {
	var c Config
	if err := yaml.Unmarshal(workline.DefaultRouting, &c); err != nil {
		return nil, fmt.Errorf("default routing: %w", err)
	}
	var project struct {
		Routing *Config `yaml:"routing"`
	}
	data, err := os.ReadFile(filepath.Join(repo, ".workline", "config.yaml"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := role.CheckConfig(data); err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &project); err != nil {
		return nil, fmt.Errorf(".workline/config.yaml: %w", err)
	}
	if err := guardsKept(data, c); err != nil {
		return nil, err
	}
	if p := project.Routing; p != nil {
		for event, steps := range p.Events {
			c.Events[event] = steps
		}
		if p.Handoffs != nil {
			c.Handoffs = p.Handoffs
		}
		if p.MaxHandoffs > 0 {
			c.MaxHandoffs = p.MaxHandoffs
		}
		for event, stop := range p.FailFast {
			if c.FailFast == nil {
				c.FailFast = map[string]bool{}
			}
			c.FailFast[event] = stop
		}
		if p.States != nil {
			c.States = p.States
		}
		if p.MaxHops > 0 {
			c.MaxHops = p.MaxHops
		}
		if p.ReconcileMax > 0 {
			c.ReconcileMax = p.ReconcileMax
		}
		if err := checkWIP(p.WIP, c.States); err != nil {
			return nil, role.ConfigErrorf("%s", err)
		}
		for state, n := range p.WIP {
			if c.WIP == nil {
				c.WIP = map[string]int{}
			}
			c.WIP[state] = n
		}
		if p.Revisit != nil {
			if *p.Revisit < 0 {
				return nil, role.ConfigErrorf("routing.revisit is %d: a number of days, 0 for never", *p.Revisit)
			}
			c.Revisit = p.Revisit
		}
		if p.StalledHours != nil {
			if *p.StalledHours < 0 {
				return nil, role.ConfigErrorf("routing.stalled-hours is %d: a number of hours, 0 for never", *p.StalledHours)
			}
			c.StalledHours = p.StalledHours
		}
		if err := checkTimed(p.Timed); err != nil {
			return nil, role.ConfigErrorf("%s", err)
		}
		c.Timed = p.Timed
		if err := checkStale(p.Stale, c.States); err != nil {
			return nil, role.ConfigErrorf("%s", err)
		}
		for state, days := range p.Stale {
			if c.Stale == nil {
				c.Stale = map[string]int{}
			}
			c.Stale[state] = days
		}
		for moment, seconds := range p.Budgets {
			if !(seconds > 0) || math.IsInf(seconds, 1) { // NaN and infinity too: neither is ever gone over
				return nil, role.ConfigErrorf("routing.budgets.%s is %v: a budget is a number of seconds above 0", moment, seconds)
			}
			if c.Budgets == nil {
				c.Budgets = map[string]float64{}
			}
			c.Budgets[moment] = seconds
		}
	}
	if err := checkStates(c.States); err != nil {
		return nil, role.ConfigErrorf("%s", err)
	}
	for state := range c.WIP {
		if _, ok := c.State(state); !ok {
			delete(c.WIP, state) // a shipped limit on a state the project's table lacks
		}
	}
	if err := checkWIPCycle(c.WIP, c.States); err != nil {
		return nil, role.ConfigErrorf("%s", err)
	}
	for state := range c.Stale {
		if _, ok := c.State(state); !ok {
			delete(c.Stale, state) // the same for an age limit
		}
	}
	return &c, nil
}

// Budget is the moment's wait budget, in seconds; false when it has none
// (main after a merge, the night, the release wait for nobody).
func (c *Config) Budget(moment string) (float64, bool) {
	seconds, ok := c.Budgets[moment]
	return seconds, ok && seconds > 0
}

// StopsAtFirst reports whether the first step of event that does not pass
// stops the line: it does, unless the routing sets `fail-fast: false` for it.
func (c *Config) StopsAtFirst(event string) bool {
	stop, set := c.FailFast[event]
	return stop || !set
}

// Allowed reports whether role from may hand over to role to.
func (c *Config) Allowed(from, to string) bool {
	if c.Handoffs == nil {
		return false
	}
	for _, e := range *c.Handoffs {
		if e.From == from && e.To == to {
			return true
		}
	}
	return false
}

// Follows reports whether a line runs role then after role first, in the
// same event's steps: the reviewer after the product owner reads the specs
// it refined (#128).
func (c *Config) Follows(first, then string) bool {
	for _, steps := range c.Events {
		i := slices.Index(steps, first)
		if i >= 0 && slices.Contains(steps[i+1:], then) {
			return true
		}
	}
	return false
}

// Runs reports whether any event's line runs role: the developer waits
// for the tester's tests only where the project routes the tester
// (ADR-0055).
func (c *Config) Runs(role string) bool {
	for _, steps := range c.Events {
		if slices.Contains(steps, role) {
			return true
		}
	}
	return false
}
