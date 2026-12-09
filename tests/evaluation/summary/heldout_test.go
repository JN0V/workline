package main

import (
	"bytes"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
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
	t.Run("an unscored rerun", func(t *testing.T) {
		// Case b rerun in r1 and unscored: b is not scored in r1, its old row void.
		s := heldOutScores([]heldRow{row("tester/a", "r1", "01", 1, 1), row("tester/b", "r1", "02", 0, 4), row("tester/b", "r1", "09", 0, 0)})[k]
		if len(s.runs) != 1 || !near(s.runs[0], 10) {
			t.Fatalf("runs %v, want [10]", s.runs)
		}
	})
	t.Run("a run with no case scored", func(t *testing.T) {
		// r2's only case unscored: r2 is no run of 0, it is said apart.
		s := heldOutScores([]heldRow{row("tester/a", "r1", "01", 1, 1), row("tester/a", "r2", "02", 0, 0)})[k]
		if len(s.runs) != 1 || !near(s.mean, 10) || len(s.unscored) != 1 || s.unscored[0] != "r2" {
			t.Fatalf("%+v, want one run of 10, r2 not counted", s)
		}
		// No run scored at all: no score, not a 0.
		none := heldOutScores([]heldRow{row("tester/a", "r3", "03", 0, 0)})[k]
		if len(none.runs) != 0 || len(none.unscored) != 1 {
			t.Fatalf("%+v, want no run, r3 not counted", none)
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
	t.Run("the arm as dispatched", func(t *testing.T) {
		// Another commit or agent asked is another score; the scorer's
		// rows are no role's.
		rows := []heldRow{row("tester/a", "r1", "01", 1, 1), row("tester/b", "r1", "02", 0, 1),
			{kase: "tester/a", version: "v2", agent: "claude", run: "r9", date: "03", got: 0, total: 1},
			{kase: "tester/a", version: "v1", agent: "claude:opus", run: "r8", date: "04", got: 0, total: 1},
			{kase: "scorer/tester/a", version: "v1", agent: "claude", run: "r1", date: "05", got: 0, total: 1}}
		scores := heldOutScores(rows)
		if len(scores) != 3 || !near(scores[k].mean, 5) || len(scores[k].runs) != 1 {
			t.Fatalf("%+v: want 3 arms, v1/claude one run of 5", scores)
		}
	})
}

// A held-out row's score is read even when it holds none: an unscored
// rerun still replaces its case's row in its run.
func TestHeldScoreOf(t *testing.T) {
	if n, d := heldScoreOf("3/4"); n != 3 || d != 4 {
		t.Errorf("3/4 read %v/%v", n, d)
	}
	if n, d := heldScoreOf(""); n != 0 || d != 0 {
		t.Errorf("no score read %v/%v", n, d)
	}
}

// Each held-out score prints with the scorer's known error, about ±1
// point (the owner's decision of 2026-12-07, docs/spec/conformance/
// heldout-scorer.md, "The last draw"); a role with no run scored
// prints no score, so no error either.
func TestHeldOutPrintsKnownError(t *testing.T) {
	var b bytes.Buffer
	printHeldOut(&b, []heldRow{
		{kase: "tester/a", version: "v1", agent: "claude", run: "r1", date: "01", got: 1, total: 1},
		{kase: "tester/a", version: "v1", agent: "claude", run: "r2", date: "02", got: 1, total: 2},
		{kase: "reviewer/a", version: "v1", agent: "claude", run: "r3", date: "03", got: 0, total: 0},
	}, nil)
	var tester, reviewer string
	for _, line := range strings.Split(b.String(), "\n") {
		switch {
		case strings.HasPrefix(line, "tester"):
			tester = line
		case strings.HasPrefix(line, "reviewer"):
			reviewer = line
		}
	}
	if !strings.Contains(tester, "7.50 ±1") {
		t.Errorf("tester line %q, want its score 7.50 with ±1", tester)
	}
	if reviewer == "" || strings.Contains(reviewer, "±1") {
		t.Errorf("reviewer line %q, want a line with no score nor error", reviewer)
	}
}

// A case whose replayed act is not the one that wrote its fault
// (reference.yaml's act-not-fault) stays in the role's score; a second
// line gives the score without it, its count named. An arm that did not
// play it gets no second line.
func TestHeldOutPrintsWithoutActNotFault(t *testing.T) {
	var b bytes.Buffer
	printHeldOut(&b, []heldRow{
		{kase: "developer/a", version: "v1", agent: "claude", run: "r1", date: "01", got: 1, total: 1},
		{kase: "developer/b", version: "v1", agent: "claude", run: "r1", date: "02", got: 0, total: 2},
		{kase: "developer/a", version: "v1", agent: "claude", run: "r2", date: "03", got: 1, total: 2},
		{kase: "developer/b", version: "v1", agent: "claude", run: "r2", date: "04", got: 0, total: 2},
		{kase: "tester/a", version: "v1", agent: "claude", run: "r3", date: "05", got: 1, total: 1},
	}, map[string]bool{"developer/b": true})
	var all, without string
	lines := 0
	for _, line := range strings.Split(b.String(), "\n") {
		switch {
		case strings.HasPrefix(line, "developer without 1 act-not-fault"):
			without = line
		case strings.HasPrefix(line, "developer"):
			all = line
		case strings.HasPrefix(line, "tester without"):
			t.Errorf("tester line %q: it played no case apart", line)
		}
		if line != "" {
			lines++
		}
	}
	// With b: r1 (10 + 0) / 2 = 5, r2 (5 + 0) / 2 = 2.5; without: r1 10, r2 5.
	if !strings.Contains(all, "3.75 ±1") || !strings.Contains(without, "7.50 ±1") || !strings.Contains(without, "10.00 5.00") {
		t.Errorf("developer %q, without %q: want 3.75 with b, 7.50 (10.00 5.00) without", all, without)
	}
	if lines != 4 { // the header, developer twice, tester once
		t.Errorf("%d lines, want 4:\n%s", lines, b.String())
	}
}

// The cases apart are read from reference.yaml beside the results, else
// the repository's: those with a non-empty act-not-fault alone.
func TestActNotFaultRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "heldout"), 0o755); err != nil {
		t.Fatal(err)
	}
	ref := "developer/a:\n  verdict: send-back\n  act-not-fault: 'an earlier round wrote it'\ndeveloper/b:\n  verdict: accept\n"
	if err := os.WriteFile(filepath.Join(dir, "heldout", "reference.yaml"), []byte(ref), 0o644); err != nil {
		t.Fatal(err)
	}
	got := actNotFault(filepath.Join(dir, "results.tsv"))
	if len(got) != 1 || !got["developer/a"] {
		t.Errorf("apart %v, want developer/a alone", got)
	}
	// One that does not read: none apart, and said, never silently.
	if err := os.WriteFile(filepath.Join(dir, "heldout", "reference.yaml"), []byte("developer/a: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, w, _ := os.Pipe()
	stderr := os.Stderr
	os.Stderr = w
	got = actNotFault(filepath.Join(dir, "results.tsv"))
	os.Stderr = stderr
	_ = w.Close()
	said, _ := io.ReadAll(r)
	if got != nil || !strings.Contains(string(said), "no score without the act-not-fault cases") {
		t.Errorf("apart %v, said %q: want none, and the error said", got, said)
	}
}
