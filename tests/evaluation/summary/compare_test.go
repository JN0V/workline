package main

import (
	"bytes"
	"strings"
	"testing"
)

// An arm is read against its baseline case by case: each case's mean
// over its runs, the difference, wins and losses, a sign-flip p and a
// bootstrap interval; a case one side alone scored is left out, said.
func TestComparePairsCases(t *testing.T) {
	arm, err := readArm(strings.NewReader(
		"case\trun\tscore\tdate\n" +
			"r/a\t1\t1/1\t01\n" + "r/a\t2\t0/1\t02\n" + // a: 5
			"r/b\t1\t2/2\t03\n" + "r/b\t1\t0/2\t02\n" + // b: the later row, 10
			"r/c\t1\t0/1\t04\n" + // c: 0
			"r/d\t1\t1/1\t05\n" + // d: the baseline has none
			"r/e\t1\t\t06\n")) // unscored
	if err != nil {
		t.Fatal(err)
	}
	// A kept row, no header: results.tsv's columns.
	row := func(kase, score, run string) string {
		return "2026-12-08\tv\tclaude\tm\te\t" + kase + "\t" + score + "\t1\t1\t1\t0\t1\t\t\t\t\t" + run + "\n"
	}
	base, err := readArm(strings.NewReader(row("r/a", "0/1", "9-1") + row("r/b", "1/2", "9-1") + row("r/c", "0/1", "9-1") + row("r/b", "1/2", "9-2")))
	if err != nil {
		t.Fatal(err)
	}
	p := comparePaired(arm, base)
	if strings.Join(p.cases, " ") != "r/a r/b r/c" || len(p.only) != 1 {
		t.Fatalf("cases %v, only %v", p.cases, p.only)
	}
	if !near(p.diff[0], 5) || !near(p.diff[1], 5) || !near(p.diff[2], 0) || !near(p.mean, 10.0/3) {
		t.Fatalf("differences %v, mean %v", p.diff, p.mean)
	}
	if p.wins != 2 || p.ties != 1 || p.losses != 0 {
		t.Errorf("wins %d ties %d losses %d", p.wins, p.ties, p.losses)
	}
	// Signs of (5, 5, 0): |sum| ≥ 10 for ++ and −− of the two fives, each
	// with either sign of the 0: 4 of 8.
	if !near(p.p, 0.5) {
		t.Errorf("p %v, want 0.5", p.p)
	}
	if p.low > p.mean || p.high < p.mean || p.low < -10 || p.high > 10 {
		t.Errorf("interval [%v, %v] around %v", p.low, p.high, p.mean)
	}
	// Arm runs: 1 = (10+10+0)/3, 2 = 0 (a alone); baseline runs 9-1 = (0+5+0)/3, 9-2 = 5.
	if len(p.armRuns) != 2 || !near(p.armRuns[0], 20.0/3) || !near(p.baseRuns[1], 5) {
		t.Errorf("arm runs %v, baseline runs %v", p.armRuns, p.baseRuns)
	}
	var out bytes.Buffer
	printPaired(&out, p)
	for _, want := range []string{"r/b", "+5.00", "2 wins, 1 ties, 0 losses", "sign-flip p 0.500", "left out, scored by one side only: arm: r/d"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

// Past 20 cases, the p is drawn: an arm that wins every case is far
// below 0.05, one that matches its baseline is 1.
func TestSignFlipDrawsPastTwenty(t *testing.T) {
	win, same := make([]float64, 30), make([]float64, 30)
	for i := range win {
		win[i] = 1
	}
	if p := signFlip(win); p > 0.001 {
		t.Errorf("all wins: p %v", p)
	}
	if p := signFlip(same); p != 1 {
		t.Errorf("all ties: p %v", p)
	}
}
