package simulator

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/agent"
)

// unreadTester is an agent whose tester never gives an answer that reads:
// each call fails with the next of its reasons, and the feedback each call
// was given is kept, by run. The other roles answer as the simulator's
// fake does.
type unreadTester struct {
	sim  *simAgent
	whys []string
	told map[string][]string // a run's folder -> the feedback of each of its calls
}

func (u *unreadTester) Propose(r agent.Request) (agent.Call, error) {
	if r.Role.Name != "tester" {
		return u.sim.Propose(r)
	}
	fb, _ := os.ReadFile(filepath.Join(r.RunDir, "out", "feedback.md"))
	u.told[r.RunDir] = append(u.told[r.RunDir], string(fb))
	reason := "a later answer that does not read"
	if n := len(u.told[r.RunDir]); n <= len(u.whys) {
		reason = u.whys[n-1]
	}
	if err := os.WriteFile(filepath.Join(r.RunDir, "out", "agent-answer.txt"), []byte("Here are my tests.\n"), 0o644); err != nil {
		return agent.Call{}, err
	}
	return agent.Call{Agent: "fake", Model: "sim"}, fmt.Errorf("%w: %s", agent.ErrInvalidOutput, reason)
}

// Retry told the cause
// Given a tester's answer refused with 'proposal 1 holds 2 kinds (scenario,
// tests)',
// When the retry's answer is refused with 'yaml: line 9: could not find
// expected ':'',
// Then the message the agent reads on its next ask holds both, the first
// one first.
func TestRetryMessageHoldsEveryRefusalFirstFirst(t *testing.T) {
	i := slices.IndexFunc(traces, func(tr trace) bool { return tr.name == "trial-16-fresh" })
	if i < 0 {
		t.Fatal("no trace trial-16-fresh")
	}
	const first, second = "proposal 1 holds 2 kinds (scenario, tests)", "yaml: line 9: could not find expected ':'"
	sim := &simAgent{}
	w := newWorld(t, traces[i], sim)
	ag := &unreadTester{sim: sim, whys: []string{first, second, "yaml: line 2: did not find expected key"}, told: map[string][]string{}}
	defer agent.Hook("unread", ag)()
	var told []string
	for k := 0; k < w.k() && told == nil; k++ {
		tick = k
		at := start.Add(time.Duration(k) * period)
		t.Setenv(clock.Fixed, at.Format(time.RFC3339))
		before, err := w.read()
		states.RunWith(states.ReconcileEvent, runner.Options{Repo: w.repo, RolesDir: w.roles, AI: "hook:unread",
			Forge: "fake:" + w.forge, OpenMergeRequest: true}, &states.Gates{})
		if err == nil {
			w.dateLabels(before, at)
		}
		w.between(t, at.Add(period/2), nil)
		for _, calls := range ag.told {
			if len(calls) >= 3 {
				told = calls
			}
		}
	}
	if told == nil {
		t.Fatalf("no tester run asked its agent three times: %v", ag.told)
	}
	if !strings.Contains(told[1], first) {
		t.Errorf("the second ask was told %q, want the first refusal %q", told[1], first)
	}
	at1, at2 := strings.Index(told[2], first), strings.Index(told[2], second)
	if at1 < 0 || at2 < 0 {
		t.Fatalf("the third ask was told %q, want both %q and %q", told[2], first, second)
	}
	if at1 > at2 {
		t.Errorf("the third ask was told the second refusal before the first: %q", told[2])
	}
}
