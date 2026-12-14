package routing

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// configured is a repository holding config as its .workline/config.yaml.
func configured(t *testing.T, config string) string {
	t.Helper()
	repo := t.TempDir()
	if config == "" {
		return repo
	}
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func shipped(t *testing.T, config string) *Config {
	t.Helper()
	cfg, err := Load(configured(t, config))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Each row of the shipped table: the label says the state, the state wakes
// its role where the project routes it on issue, and names the next.
func TestStatesEveryRow(t *testing.T) {
	cfg := shipped(t, "routing: {events: {issue: [tester, developer]}}\n")
	for _, c := range []struct {
		label, state, role, next string
	}{
		{"workline:blocked", "blocked", "", ""},
		{"workline:developing", "doing", "", ""},
		{"workline:ready", "ready", "developer", "doing"},
		{"workline:needs-tests", "tests", "tester", "ready"},
		{"workline:to-refine", "refine", "", "tests"}, // the product owner, not routed on issue
	} {
		s, role, why := cfg.Wakes([]string{"bug", c.label}, "issue")
		if s.Name != c.state || role != c.role || s.Next != c.next {
			t.Errorf("%s: state %q wakes %q, next %q (%s); want %q, %q, %q", c.label, s.Name, role, s.Next, why, c.state, c.role, c.next)
		}
		if role == "" && why == "" {
			t.Errorf("%s wakes nobody and says not why", c.label)
		}
	}
	if s, role, why := cfg.Wakes([]string{"bug"}, "issue"); s.Name != "" || role != "" || !strings.Contains(why, "no state") {
		t.Errorf("an issue with no state's label: %q %q %q", s.Name, role, why)
	}
}

// Two labels: the table's order settles it, Blocked and the claim first.
func TestStatesOrderSettles(t *testing.T) {
	cfg := shipped(t, "")
	for labels, want := range map[string]string{
		"workline:ready workline:developing":  "doing",
		"workline:ready workline:blocked":     "blocked",
		"workline:to-refine workline:ready":   "ready",
		"workline:needs-tests workline:ready": "ready",
	} {
		if s, _ := cfg.StateOf(strings.Fields(labels)); s.Name != want {
			t.Errorf("%s: %q, want %q", labels, s.Name, want)
		}
	}
}

// A state is a role's only where the project routes it: the shipped
// line routes no role on issue.
func TestStatesWakeOnlyRouted(t *testing.T) {
	cfg := shipped(t, "")
	if _, role, why := cfg.Wakes([]string{"workline:ready"}, "issue"); role != "" || !strings.Contains(why, "does not route on issue") {
		t.Errorf("ready, nothing routed: %q (%s)", role, why)
	}
}

// A move puts the state's label on and every other state's off, one call.
func TestStatesMoveExclusive(t *testing.T) {
	cfg := shipped(t, "")
	add, remove, err := cfg.Move("ready")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(add, []string{"workline:ready"}) || len(remove) != len(cfg.States)-1 || slices.Contains(remove, "workline:ready") {
		t.Errorf("move to ready: +%v -%v", add, remove)
	}
	if _, _, err := cfg.Move("done"); err == nil {
		t.Error("a move to no state")
	}
}

// A project's table replaces the shipped one; one the line cannot read is
// refused as a config error: a `next` or a `needs` naming no other state.
func TestStatesProjectTable(t *testing.T) {
	cfg := shipped(t, "routing: {states: [{name: a, label: x}, {name: b, label: y, role: tester, next: a}], max-hops: 3}\n")
	if len(cfg.States) != 2 || cfg.MaxHops != 3 {
		t.Errorf("the project's table: %+v, max-hops %d", cfg.States, cfg.MaxHops)
	}
	if s, _ := shipped(t, "").State("ready"); s.Needs != "tests" {
		t.Errorf("the shipped ready needs %q, want tests", s.Needs)
	}
	if shipped(t, "").MaxHops != 8 {
		t.Error("the shipped max-hops is not 8")
	}
	for _, bad := range []string{
		"routing: {states: [{name: a}]}\n",
		"routing: {states: [{name: a, label: x}, {name: a, label: y}]}\n",
		"routing: {states: [{name: a, label: x}, {name: b, label: x}]}\n",
		"routing: {states: [{name: a, label: x, next: z}]}\n",
		"routing: {states: [{name: a, label: x, needs: z}]}\n",
		"routing: {states: [{name: a, label: x, needs: a}]}\n",
	} {
		if _, err := Load(configured(t, bad)); !role.IsConfigError(err) {
			t.Errorf("%s: %v, want a config error", bad, err)
		}
	}
}

// TestWIP: Ready holds 5 as shipped; a project's limit is laid over it
// state by state, 0 lifting it; a limit on no state, or below 0, is
// refused; a shipped limit on a state the project's table lacks goes.
func TestWIP(t *testing.T) {
	if cfg := shipped(t, ""); cfg.Limit("ready") != 5 || cfg.Limit("tests") != 0 {
		t.Errorf("shipped: %v", cfg.WIP)
	}
	cfg := shipped(t, "routing: {wip: {tests: 3, ready: 0}}\n")
	if cfg.Limit("tests") != 3 || cfg.Limit("ready") != 0 {
		t.Errorf("laid over: %v", cfg.WIP)
	}
	if cfg := shipped(t, "routing: {states: [{name: a, label: x}]}\n"); len(cfg.WIP) != 0 {
		t.Errorf("a shipped limit on no state of the project's table: %v", cfg.WIP)
	}
	for _, bad := range []string{"routing: {wip: {nowhere: 2}}\n", "routing: {wip: {ready: -1}}\n"} {
		if _, err := Load(configured(t, bad)); !role.IsConfigError(err) {
			t.Errorf("%s: %v, want a config error", bad, err)
		}
	}
}

// TestWIPNoRing: limits on every state of a ring of next are refused,
// a deadlock for good; one state of the ring unlimited, or no ring, is
// read. The shipped table has no ring: any limits on it are read.
func TestWIPNoRing(t *testing.T) {
	ring := "routing: {states: [{name: a, label: x, role: tester, next: b}, {name: b, label: y, role: developer, next: a}, {name: c, label: z, next: a}], wip: %s}\n"
	if _, err := Load(configured(t, fmt.Sprintf(ring, "{a: 1, b: 2}"))); !role.IsConfigError(err) || !strings.Contains(fmt.Sprint(err), "a → b") {
		t.Errorf("a ring all limited: %v, want a config error naming it", err)
	}
	for _, ok := range []string{"{a: 1}", "{a: 1, c: 3}", "{}"} {
		if _, err := Load(configured(t, fmt.Sprintf(ring, ok))); err != nil {
			t.Errorf("wip %s on a ring with a state unlimited: %v", ok, err)
		}
	}
	if _, err := Load(configured(t, "routing: {wip: {refine: 1, tests: 1, ready: 1, doing: 1, blocked: 1}}\n")); err != nil {
		t.Errorf("every shipped state limited: %v; the shipped table has no ring", err)
	}
}

// TestStale: Ready 30 days and Tests 14 as shipped; a project's limit is
// laid over them state by state, 0 lifting it; a limit on no state, or
// below 0, is refused.
func TestStale(t *testing.T) {
	if cfg := shipped(t, ""); cfg.StaleDays("ready") != 30 || cfg.StaleDays("tests") != 14 || cfg.StaleDays("refine") != 0 {
		t.Errorf("shipped: %v", cfg.Stale)
	}
	if cfg := shipped(t, "routing: {stale: {ready: 0, tests: 7}}\n"); cfg.StaleDays("ready") != 0 || cfg.StaleDays("tests") != 7 {
		t.Errorf("laid over: %v", cfg.Stale)
	}
	for _, bad := range []string{"routing: {stale: {nowhere: 2}}\n", "routing: {stale: {ready: -1}}\n"} {
		if _, err := Load(configured(t, bad)); !role.IsConfigError(err) {
			t.Errorf("%s: %v, want a config error", bad, err)
		}
	}
}

// TestRevisit: a blocked issue read again after 7 days as shipped; a
// project's days replace them, 0 turning it off; below 0 is refused.
func TestRevisit(t *testing.T) {
	if cfg := shipped(t, ""); cfg.RevisitDays() != 7 {
		t.Errorf("shipped: %d", cfg.RevisitDays())
	}
	for conf, want := range map[string]int{"routing: {revisit: 0}\n": 0, "routing: {revisit: 14}\n": 14} {
		if cfg := shipped(t, conf); cfg.RevisitDays() != want {
			t.Errorf("%s: %d, want %d", conf, cfg.RevisitDays(), want)
		}
	}
	if _, err := Load(configured(t, "routing: {revisit: -1}\n")); !role.IsConfigError(err) {
		t.Errorf("below 0: %v, want a config error", err)
	}
}
