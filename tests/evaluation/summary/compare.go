package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
)

// Compare reads an arm's rows and a baseline's, both results.tsv lines,
// and tells them apart case by case: two arms drawn on different cases
// or with a few runs each differ by chance more than their means say,
// and a case is the unit a change moves
// (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/phase2-measures-2026-12.md#arms-read-case-by-case).
//
//	go run ./tests/evaluation/summary compare arm.tsv baseline.tsv
//
// A file with no header is read in results.tsv's column order; one with
// a header needs a `case`, a `score` (got/points) and, to tell runs
// apart, a `run` column. A score is out of 10. Per case: each side's
// mean over its runs, and their difference. Over the cases both sides
// scored: the mean difference, wins, ties and losses, a paired
// sign-flip permutation p (two-sided, exact up to 20 cases), and a 95%
// bootstrap interval drawing cases, then runs within each case. Each
// side's run scores, mean and sample sd, are over those cases too.

// resultsHeader is results.tsv's header, for the rows an artifact keeps
// with none.
var resultsHeader = strings.Split("date\tworkline\tagent\tmodels\teffort\tcase\tscore\tagent calls\ttokens in\ttokens out\tcost usd\tseconds\tfailed checks\tjudge\tmeasure\tjudge tokens\trun\tfingerprint", "\t")

// armRows is a side's scores out of 10: by case, then by run.
type armRows map[string]map[string]float64

// readArm reads a side's rows. A case played twice in a run counts its
// last row by date (file order when dates tie or lack); a row with no
// run id is a run of its own; a row with no score is left out.
func readArm(in io.Reader) (armRows, error) {
	r := csv.NewReader(in)
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	all, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return armRows{}, nil
	}
	head := resultsHeader
	if has(all[0], "case") && has(all[0], "score") {
		head, all = all[0], all[1:]
	}
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	out, dates := armRows{}, map[[2]string]string{}
	for i, row := range all {
		get := func(name string) string {
			if j, ok := col[name]; ok && j < len(row) {
				return strings.TrimSpace(row[j])
			}
			return ""
		}
		got, total := heldScoreOf(get("score"))
		if total <= 0 || get("case") == "" {
			continue
		}
		run := get("run")
		if run == "" {
			run = fmt.Sprintf("row %d", i+1)
		}
		k := [2]string{get("case"), run}
		if d, seen := dates[k]; seen && get("date") < d {
			continue
		}
		dates[k] = get("date")
		if out[k[0]] == nil {
			out[k[0]] = map[string]float64{}
		}
		out[k[0]][run] = 10 * got / total
	}
	return out, nil
}

func has(row []string, name string) bool {
	for _, h := range row {
		if strings.TrimSpace(h) == name {
			return true
		}
	}
	return false
}

// paired is a comparison's numbers, over the cases both sides scored.
type paired struct {
	cases              []string
	arm, base, diff    []float64 // per case, means over its runs
	only               []string  // cases one side alone scored
	mean               float64
	wins, ties, losses int
	p                  float64
	low, high          float64 // the 95% bootstrap interval
	armRuns, baseRuns  []float64
	armMean, armSD     float64
	baseMean, baseSD   float64
}

// bootstrapDraws is how many resamples the interval is read from; the
// seed is fixed, so a table is printed the same twice.
const bootstrapDraws = 10000

func comparePaired(arm, base armRows) paired {
	var p paired
	for c := range arm {
		if _, ok := base[c]; ok {
			p.cases = append(p.cases, c)
		} else {
			p.only = append(p.only, "arm: "+c)
		}
	}
	for c := range base {
		if _, ok := arm[c]; !ok {
			p.only = append(p.only, "baseline: "+c)
		}
	}
	sort.Strings(p.cases)
	sort.Strings(p.only)
	for _, c := range p.cases {
		a, b := mean(values(arm[c])), mean(values(base[c]))
		p.arm, p.base, p.diff = append(p.arm, a), append(p.base, b), append(p.diff, a-b)
		switch d := a - b; {
		case d > 1e-9:
			p.wins++
		case d < -1e-9:
			p.losses++
		default:
			p.ties++
		}
	}
	p.mean = mean(p.diff)
	p.p = signFlip(p.diff)
	p.low, p.high = bootstrap(arm, base, p.cases)
	p.armRuns, p.baseRuns = runScores(arm, p.cases), runScores(base, p.cases)
	p.armMean, p.armSD = mean(p.armRuns), stdDev(p.armRuns, 1)
	p.baseMean, p.baseSD = mean(p.baseRuns), stdDev(p.baseRuns, 1)
	return p
}

// values is a case's run scores, in run order.
func values(runs map[string]float64) []float64 {
	ids := make([]string, 0, len(runs))
	for id := range runs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	v := make([]float64, len(ids))
	for i, id := range ids {
		v[i] = runs[id]
	}
	return v
}

// signFlip is the two-sided p of the mean difference under no effect:
// each case's difference as likely + as −. Every sign is tried up to
// 20 cases; past that, 100 000 draws with a fixed seed.
func signFlip(d []float64) float64 {
	if len(d) == 0 {
		return 1
	}
	obs := math.Abs(sum(d)) - 1e-9
	n, hits, total := len(d), 0, 0
	if n <= 20 {
		for mask := 0; mask < 1<<n; mask++ {
			s := 0.0
			for i, x := range d {
				if mask&(1<<i) != 0 {
					x = -x
				}
				s += x
			}
			if math.Abs(s) >= obs {
				hits++
			}
			total++
		}
	} else {
		rng := rand.New(rand.NewPCG(1, 2))
		for total = 0; total < 100000; total++ {
			s := 0.0
			for _, x := range d {
				if rng.IntN(2) == 0 {
					x = -x
				}
				s += x
			}
			if math.Abs(s) >= obs {
				hits++
			}
		}
	}
	return float64(hits) / float64(total)
}

// bootstrap draws the cases with replacement, then each drawn case's
// runs on each side, and reads the 2.5th and 97.5th percentiles of the
// mean difference.
func bootstrap(arm, base armRows, cases []string) (low, high float64) {
	if len(cases) == 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewPCG(3, 4))
	draw := func(v []float64) float64 {
		t := 0.0
		for range v {
			t += v[rng.IntN(len(v))]
		}
		return t / float64(len(v))
	}
	a, b := make([][]float64, len(cases)), make([][]float64, len(cases))
	for i, c := range cases {
		a[i], b[i] = values(arm[c]), values(base[c])
	}
	means := make([]float64, bootstrapDraws)
	for k := range means {
		t := 0.0
		for range cases {
			i := rng.IntN(len(cases))
			t += draw(a[i]) - draw(b[i])
		}
		means[k] = t / float64(len(cases))
	}
	sort.Float64s(means)
	return means[int(0.025*bootstrapDraws)], means[int(0.975*bootstrapDraws)-1]
}

// runScores is each run's score over the cases given: the mean of the
// cases it scored, each weighing 1, as the held-out score reads.
func runScores(side armRows, cases []string) []float64 {
	byRun := map[string][]float64{}
	for _, c := range cases {
		for run, v := range side[c] {
			byRun[run] = append(byRun[run], v)
		}
	}
	ids := make([]string, 0, len(byRun))
	for id := range byRun {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]float64, len(ids))
	for i, id := range ids {
		out[i] = mean(byRun[id])
	}
	return out
}

func sum(v []float64) float64 {
	t := 0.0
	for _, x := range v {
		t += x
	}
	return t
}

func printPaired(out io.Writer, p paired) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "case\tarm\tbaseline\tdifference\t")
	for i, c := range p.cases {
		_, _ = fmt.Fprintf(w, "%s\t%.2f\t%.2f\t%+.2f\t\n", c, p.arm[i], p.base[i], p.diff[i])
	}
	_ = w.Flush()
	for _, o := range p.only {
		_, _ = fmt.Fprintf(out, "left out, scored by one side only: %s\n", o)
	}
	_, _ = fmt.Fprintf(out, "\n%d cases: mean difference %+.2f /10, 95%% interval [%+.2f, %+.2f] (cases, then runs, drawn); %d wins, %d ties, %d losses; sign-flip p %.3f\n",
		len(p.cases), p.mean, p.low, p.high, p.wins, p.ties, p.losses, p.p)
	_, _ = fmt.Fprintf(out, "arm: %d runs, mean %.2f, sd %.2f; baseline: %d runs, mean %.2f, sd %.2f\n",
		len(p.armRuns), p.armMean, p.armSD, len(p.baseRuns), p.baseMean, p.baseSD)
}

// runCompare is `summary compare arm.tsv baseline.tsv`.
func runCompare(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: summary compare arm.tsv baseline.tsv")
	}
	var sides [2]armRows
	for i, path := range args {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		sides[i], err = readArm(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	printPaired(out, comparePaired(sides[0], sides[1]))
	return nil
}
