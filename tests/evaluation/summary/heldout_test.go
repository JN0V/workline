package main

import (
	"math"
	"testing"
)

// Each case weighs 1, its points share it: a case of 1 point and a case
// of 4 count alike in a run's score, which a sum of points would not
// (the owner, 2026-12-07). A case's k-th row is run k; another commit
// is another score.
func TestHeldOutScoreWeighsEachCaseOne(t *testing.T) {
	rows := []heldRow{
		{kase: "tester/a", version: "v1", agent: "claude", date: "2026-12-07T01", got: 1, total: 1},
		{kase: "tester/b", version: "v1", agent: "claude", date: "2026-12-07T01", got: 1, total: 4},
		{kase: "tester/a", version: "v1", agent: "claude", date: "2026-12-07T02", got: 0, total: 1},
		{kase: "tester/b", version: "v1", agent: "claude", date: "2026-12-07T02", got: 4, total: 4},
		{kase: "tester/c", version: "v1", agent: "claude", date: "2026-12-07T01", got: 0, total: 0}, // not scored
		{kase: "tester/a", version: "v2", agent: "claude", date: "2026-12-07T03", got: 1, total: 1},
	}
	scores := heldOutScores(rows)
	s := scores[heldKey{"tester", "v1", "claude"}]
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }
	// run 1: (1/1 + 1/4) / 2 × 10 = 6.25; run 2: (0 + 4/4) / 2 × 10 = 5
	if len(s.runs) != 2 || !near(s.runs[0], 6.25) || !near(s.runs[1], 5) {
		t.Fatalf("runs %v, want [6.25 5]", s.runs)
	}
	if !near(s.mean, 5.625) || !near(s.population, 0.625) || !near(s.sample, 0.625*math.Sqrt2) {
		t.Errorf("mean %v, population %v, sample %v; want 5.625, 0.625, %v", s.mean, s.population, s.sample, 0.625*math.Sqrt2)
	}
	if o := scores[heldKey{"tester", "v2", "claude"}]; len(o.runs) != 1 || !near(o.mean, 10) || o.sample != 0 {
		t.Errorf("another commit: %+v, want one run of 10, no sample spread", o)
	}
}
