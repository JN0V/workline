package main

import "testing"

// A reviewer run whose findings needed no judge names no judge and fewer
// models: the same replay case, counted once in its set.
func TestPoolCasesCountsACaseOnce(t *testing.T) {
	const kase, version, agent = "reviewer/clean-dc-251-ha-command-path", "2d69e7231", "claude"
	groups := map[key]*group{
		{kase, version, agent, "claude-sonnet-5-5", "medium", "claude-sonnet-5-5 (context)"}: {scores: []float64{0, 0}},
		{kase, version, agent, "claude-sonnet-5-5", "medium", ""}:                            {scores: []float64{1}, passes: 1},
		{kase, "9cc037b76", agent, "claude-sonnet-5-5", "medium", ""}:                        {scores: []float64{1}, passes: 1},
		{"reviewer/a-fixture", "", "", "claude-sonnet-5-5", "medium", ""}:                    {scores: []float64{1}, passes: 1},
	}
	cases := poolCases(groups)
	if len(cases) != 2 {
		t.Fatalf("%d cases, want 2: one a workline commit, the fixture left out", len(cases))
	}
	g := cases[key{kase: kase, version: version, agent: agent}]
	if g == nil || len(g.scores) != 3 || g.passes != 1 {
		t.Fatalf("the case at %s: %+v, want its 3 runs pooled, 1 full", version, g)
	}
}

// A replay case judged by its grade, played with no judge: its rows read
// 0/0, no run scored. It is left out of its set, never counted as a case
// whose every run was full.
func TestPoolCasesLeavesOutAnUnscoredCase(t *testing.T) {
	const version, agent = "2d69e7231", "claude"
	groups := map[key]*group{
		{"reviewer/wl-2726-job-token-quota-docs", version, agent, "claude-opus-5-5", "medium", ""}: {},
		{"reviewer/wl-1-a-miss", version, agent, "claude-opus-5-5", "medium", ""}:                  {scores: []float64{1}, passes: 1},
	}
	cases := poolCases(groups)
	if len(cases) != 1 || cases[key{kase: "reviewer/wl-1-a-miss", version: version, agent: agent}] == nil {
		t.Fatalf("pooled %v, want the scored case alone", cases)
	}
}

// A reviewer case judged by its grade, its rows marked graded: it is
// summed in reviewer/graded, apart from the recall on planted defects
// (reviewer/miss).
func TestReplaySetsKeepGradedApart(t *testing.T) {
	const version, agent = "2d69e7231", "claude"
	groups := map[key]*group{
		{"reviewer/wl-2726-job-token-quota-docs", version, agent, "claude-opus-5-5", "medium", "claude-opus-5-5"}: {scores: []float64{0.5}, graded: true},
		{"reviewer/wl-1-a-miss", version, agent, "claude-opus-5-5", "medium", ""}:                                 {scores: []float64{1}, passes: 1},
	}
	sets := replaySets(groups)
	graded, miss := sets[setKey{"reviewer/graded", version, agent}], sets[setKey{"reviewer/miss", version, agent}]
	if len(sets) != 2 || graded == nil || graded.cases != 1 || miss == nil || miss.cases != 1 {
		t.Fatalf("sets %v, want reviewer/graded and reviewer/miss, a case each", sets)
	}
}
