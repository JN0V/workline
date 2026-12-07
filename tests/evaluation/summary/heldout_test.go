package main

import (
	"math"
	"testing"
)

func near(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

// Each case weighs 1, its points share it: a case of 1 point and a case
// of 4 count alike in a run's score, which a sum of points would not
// (the owner, 2026-12-07). Rows are grouped by their run id, whatever
// their order; another commit is another score.
func TestHeldOutScoreWeighsEachCaseOne(t *testing.T) {
	k := heldKey{role: "tester", version: "v1", agent: "claude"}
	row := func(kase, run, date string, got, total float64) heldRow {
		return heldRow{kase: kase, version: "v1", agent: "claude", run: run, date: date, got: got, total: total}
	}
	t.Run("interleaved", func(t *testing.T) {
		// CI jobs of two runs land in any order.
		rows := []heldRow{
			row("tester/b", "r2", "01", 4, 4), row("tester/a", "r1", "02", 1, 1),
			row("tester/a", "r2", "03", 0, 1), row("tester/b", "r1", "04", 1, 4),
			row("tester/c", "r1", "05", 0, 0), // not scored
		}
		s := heldOutScores(rows)[k]
		// r1: (1/1 + 1/4) / 2 × 10 = 6.25; r2: (0 + 4/4) / 2 × 10 = 5
		if len(s.runs) != 2 || !near(s.runs[0], 6.25) || !near(s.runs[1], 5) {
			t.Fatalf("runs %v, want [6.25 5]", s.runs)
		}
		if !near(s.mean, 5.625) || !near(s.population, 0.625) || !near(s.sample, 0.625*math.Sqrt2) {
			t.Errorf("mean %v, population %v, sample %v", s.mean, s.population, s.sample)
		}
	})
	t.Run("a case missing in a run", func(t *testing.T) {
		// r2 lacks case b: its score is over a alone, r1's rows unmoved.
		s := heldOutScores([]heldRow{row("tester/a", "r1", "01", 1, 1), row("tester/b", "r1", "02", 0, 4), row("tester/a", "r2", "03", 1, 1)})[k]
		if len(s.runs) != 2 || !near(s.runs[0], 5) || !near(s.runs[1], 10) {
			t.Fatalf("runs %v, want [5 10]", s.runs)
		}
	})
	t.Run("a rerun completes its run", func(t *testing.T) {
		// Case b of r1 rerun later, naming r1: it replaces r1's row, no third run.
		s := heldOutScores([]heldRow{
			row("tester/a", "r1", "01", 1, 1), row("tester/b", "r1", "02", 0, 4),
			row("tester/a", "r2", "03", 1, 1), row("tester/b", "r2", "04", 4, 4),
			row("tester/b", "r1", "09", 4, 4),
		})[k]
		if len(s.runs) != 2 || !near(s.runs[0], 10) || !near(s.runs[1], 10) {
			t.Fatalf("runs %v, want [10 10]", s.runs)
		}
	})
	t.Run("rows with no run id", func(t *testing.T) {
		// The mean over cases of each case's mean share, no run, no spread.
		scores := heldOutScores([]heldRow{row("tester/a", "", "01", 1, 1), row("tester/a", "", "02", 0, 1), row("tester/b", "", "03", 4, 4)})
		s := scores[heldKey{role: "tester", version: "v1", agent: "claude", runless: true}]
		if len(s.runs) != 0 || !near(s.mean, 7.5) || s.sample != 0 {
			t.Fatalf("%+v, want mean 7.5 ((0.5 + 1) / 2 × 10), no runs", s)
		}
	})
	t.Run("another commit or model", func(t *testing.T) {
		rows := []heldRow{row("tester/a", "r1", "01", 1, 1)}
		rows = append(rows, heldRow{kase: "tester/a", version: "v1", agent: "claude", models: "m2", run: "r1", date: "02", got: 0, total: 1})
		scores := heldOutScores(rows)
		if len(scores) != 2 || !near(scores[k].mean, 10) {
			t.Fatalf("%+v: another model is another score", scores)
		}
	})
}
