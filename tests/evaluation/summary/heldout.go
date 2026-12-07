package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
)

// The held-out set's score (docs/spec/conformance/heldout.md, "The
// score"): each case weighs 1, its points share that weight. A run's
// score is the mean, over the cases it scored, of the points it got in a
// case over that case's points, times 10; a role's, the mean of its
// runs' (the owner, 2026-12-07).

// heldRow is one held-out row of results.tsv: a case played once.
type heldRow struct {
	kase, version, agent, date string
	got, total                 float64
}

type heldKey struct{ role, version, agent string }

// heldScore is a role's score at one workline commit and agent: each
// run's, their mean and spread.
type heldScore struct {
	runs                     []float64
	mean, sample, population float64
}

// heldOutScores groups the rows by role, workline commit and agent. A
// case's rows, in date order, are its runs: the k-th row of each case
// is run k (`go test -count=N` plays every case N times).
func heldOutScores(rows []heldRow) map[heldKey]heldScore {
	byCase := map[heldKey]map[string][]heldRow{}
	for _, r := range rows {
		if r.total <= 0 {
			continue
		}
		role, _, _ := strings.Cut(r.kase, "/")
		k := heldKey{role, r.version, r.agent}
		if byCase[k] == nil {
			byCase[k] = map[string][]heldRow{}
		}
		byCase[k][r.kase] = append(byCase[k][r.kase], r)
	}
	out := map[heldKey]heldScore{}
	for k, cases := range byCase {
		var perRun [][]float64 // run k: each case's share
		for _, rs := range cases {
			sort.SliceStable(rs, func(i, j int) bool { return rs[i].date < rs[j].date })
			for i, r := range rs {
				for len(perRun) <= i {
					perRun = append(perRun, nil)
				}
				perRun[i] = append(perRun[i], r.got/r.total)
			}
		}
		var s heldScore
		for _, shares := range perRun {
			s.runs = append(s.runs, 10*mean(shares))
		}
		s.mean, s.sample, s.population = mean(s.runs), stdDev(s.runs, 1), stdDev(s.runs, 0)
		out[k] = s
	}
	return out
}

// stdDev is the spread of v around its mean, over n-ddof: 1 for a
// sample's, 0 for the population's; 0 when too few values.
func stdDev(v []float64, ddof int) float64 {
	if len(v)-ddof <= 0 {
		return 0
	}
	m, t := mean(v), 0.0
	for _, x := range v {
		t += (x - m) * (x - m)
	}
	return math.Sqrt(t / float64(len(v)-ddof))
}

// printHeldOut prints each role's held-out score, out of 10.
func printHeldOut(rows []heldRow) {
	scores := heldOutScores(rows)
	if len(scores) == 0 {
		return
	}
	keys := make([]heldKey, 0, len(scores))
	for k := range scores {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "held-out role\tworkline\tagent\truns\tscore /10\tstd dev (sample)\tstd dev (population)\teach run\t")
	for _, k := range keys {
		s := scores[k]
		each := make([]string, len(s.runs))
		for i, r := range s.runs {
			each[i] = fmt.Sprintf("%.2f", r)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%.2f\t%.2f\t%.2f\t%s\t\n", k.role, k.version, k.agent, len(s.runs), s.mean, s.sample, s.population, strings.Join(each, " "))
	}
	_ = w.Flush()
}
