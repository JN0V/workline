package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/contract"
	"github.com/JN0V/workline/internal/runner/role"
)

// fixtureActs is a role keeping the backlog, for the runner's tests: its
// plan decides every act done, or there is no plan (none), and it logs
// what the runner asks of it.
type fixtureActs struct {
	none bool
	log  []string
}

func (x *fixtureActs) offer() *contract.Acts {
	return &contract.Acts{
		Kinds: []string{"close"},
		Plan: func(from contract.PlanFrom) (contract.ActsPlan, error) {
			x.log = append(x.log, "plan "+from.Role)
			if x.none {
				return nil, nil
			}
			return fixturePlan{x}, nil
		},
		Verification: func(a contract.Applying, _ intent.Intention) error {
			x.log = append(x.log, fmt.Sprintf("verification %d", a.Index()))
			return nil
		},
	}
}

// fixturePlan is fixtureActs' plan: every act done, each call logged.
type fixturePlan struct{ x *fixtureActs }

func (p fixturePlan) Acts(int) bool { return true }

func (p fixturePlan) Apply(a contract.Applying, kind string) error {
	p.x.log = append(p.x.log, fmt.Sprintf("apply %s %d", kind, a.Index()))
	return nil
}

func (p fixturePlan) WriteBack(contract.Applying) error {
	p.x.log = append(p.x.log, "write back")
	return nil
}

func (p fixturePlan) Findings() []verdict.Finding { return nil }

// applyWith applies intents as the role keeper's run, on a fake forge,
// the registry holding the fixture x: what the run says, and the error.
func applyWith(t *testing.T, x *fixtureActs, intents []intent.Intention) (*Result, error) {
	t.Helper()
	reg := contract.NewRegistry()
	reg.Join("keeper", contract.Role{Acts: x.offer()})
	defer contract.UseForTest(reg)()
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(state, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &role.Role{Name: "keeper", Intentions: []string{"close", "verification"}}
	st := runState{Role: r.Name, Repo: t.TempDir(), Forge: "fake:" + state}
	res := &Result{Status: verdict.Pass}
	return res, applyAll(r, nil, st, runDir, intents, res)
}

var actsIntents = []intent.Intention{
	{Kind: "close", Value: map[string]any{"issue": 1}},
	{Kind: "verification", Value: map[string]any{"issue": 2, "text": "a plan"}},
	{Kind: "close", Value: map[string]any{"issue": 3}},
}

// Given a role keeping the backlog, joined with its acts, When a run's
// intentions are applied, Then its plan is asked once, each act reaches
// the plan with its kind and its intention's index, the verification
// reaches the role, and the plan is written back once, after the acts.
func TestTheRunnerReachesTheActsThroughTheContract(t *testing.T) {
	x := &fixtureActs{}
	res, err := applyWith(t, x, actsIntents)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"plan keeper", "apply close 0", "verification 1", "apply close 2", "write back"}; !slices.Equal(x.log, want) {
		t.Errorf("asked %q, want %q", x.log, want)
	}
	if want := []string{"close", "verification", "close"}; !slices.Equal(res.Applied, want) {
		t.Errorf("applied %q, want %q", res.Applied, want)
	}
}

// Given a role keeping the backlog whose plan is none, When the run's
// intentions are applied, Then an act does nothing and is not counted
// applied, the verification still reaches the role, and nothing is
// written back.
func TestNoPlanAppliesNoAct(t *testing.T) {
	x := &fixtureActs{none: true}
	res, err := applyWith(t, x, actsIntents)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"plan keeper", "verification 1"}; !slices.Equal(x.log, want) {
		t.Errorf("asked %q, want %q", x.log, want)
	}
	if want := []string{"verification"}; !slices.Equal(res.Applied, want) {
		t.Errorf("applied %q, want %q", res.Applied, want)
	}
}

// Given no role keeping the backlog joined, When a verification or a
// kind no role offers is applied, Then each is refused, saying no role
// keeps the backlog.
func TestNoActsJoinedIsSaid(t *testing.T) {
	defer contract.UseForTest(contract.NewRegistry())()
	for _, kind := range []string{"verification", "close"} {
		err := (&applier{}).apply(intent.Intention{Kind: kind, Value: map[string]any{"issue": 1}})
		if !errors.Is(err, errNoActs) {
			t.Errorf("%s with no role keeping the backlog: %v, want %v", kind, err, errNoActs)
		}
	}
}
