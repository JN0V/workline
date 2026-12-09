package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"go.yaml.in/yaml/v3"
)

// The held-out set's score (docs/spec/conformance/heldout.md, "The
// score"): each case weighs 1, its points share that weight. A run's
// score is the mean, over the cases it scored, of the points it got in a
// case over that case's points, times 10; a role's, the mean of its
// runs' (the owner, 2026-12-07).

// heldRow is one held-out row of results.tsv: a case played once, in
// the run its `run` column names ("" in rows written before it).
type heldRow struct {
	kase, version, agent, run, date string
	got, total                      float64
}

// heldKey is the arm as dispatched: the role, the workline commit and
// the agent asked (its `agent` column). The models and judge a row
// names are those that answered, from case to case, and split nothing.
// Rows with no run id stand apart from those with one.
type heldKey struct {
	role, version, agent string
	runless              bool
}

// heldScore is a role's score: each run's, their mean and spread. Rows
// with no run id give the mean alone: the mean over cases of each
// case's mean share, no run told apart, no spread.
type heldScore struct {
	runs                     []float64
	mean, sample, population float64
	unscored                 []string // runs with no case scored: no score, never a 0
}

// heldOutScores groups the rows, then by run id. In a run, a case's
// last row by date counts, scored or not: a rerun of one case, naming
// the run it completes, replaces that case's row there and makes no run
// of its own; an unscored rerun leaves the case unscored in that run.
func heldOutScores(rows []heldRow) map[heldKey]heldScore {
	type caseRun struct{ kase, run string }
	groups := map[heldKey]map[caseRun]heldRow{}
	runless := map[heldKey]map[string][]float64{}
	for _, r := range rows {
		role, _, _ := strings.Cut(r.kase, "/")
		if role == "scorer" { // the scorer's check of a case, not a role's run
			continue
		}
		k := heldKey{role, r.version, r.agent, r.run == ""}
		if k.runless {
			if r.total <= 0 {
				continue
			}
			if runless[k] == nil {
				runless[k] = map[string][]float64{}
			}
			runless[k][r.kase] = append(runless[k][r.kase], r.got/r.total)
			continue
		}
		if groups[k] == nil {
			groups[k] = map[caseRun]heldRow{}
		}
		cr := caseRun{r.kase, r.run}
		if old, ok := groups[k][cr]; !ok || r.date >= old.date {
			groups[k][cr] = r
		}
	}
	out := map[heldKey]heldScore{}
	for k, rows := range groups {
		shares := map[string][]float64{}
		for cr, r := range rows {
			if r.total > 0 { // a case's last row unscored: not scored in that run
				shares[cr.run] = append(shares[cr.run], r.got/r.total)
			} else if shares[cr.run] == nil {
				shares[cr.run] = []float64{}
			}
		}
		ids := make([]string, 0, len(shares))
		for id := range shares {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var s heldScore
		for _, id := range ids {
			if len(shares[id]) == 0 { // every case of it unscored: nothing measured
				s.unscored = append(s.unscored, id)
				continue
			}
			s.runs = append(s.runs, 10*mean(shares[id]))
		}
		s.mean, s.sample, s.population = mean(s.runs), stdDev(s.runs, 1), stdDev(s.runs, 0)
		out[k] = s
	}
	for k, cases := range runless {
		var each []float64
		for _, v := range cases {
			each = append(each, mean(v))
		}
		out[k] = heldScore{mean: 10 * mean(each)}
	}
	return out
}

// heldScoreOf reads a row's score, got/total; 0, 0 when it holds none.
func heldScoreOf(score string) (got, total float64) {
	g, t, ok := strings.Cut(score, "/")
	if !ok {
		return 0, 0
	}
	n, err1 := strconv.ParseFloat(g, 64)
	d, err2 := strconv.ParseFloat(t, 64)
	if err1 != nil || err2 != nil {
		return 0, 0
	}
	return n, d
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

// heldKnownError is the scorer's known error, printed beside each
// held-out score: about ±1 point, the owner's decision of 2026-12-07
// when the scorer's check (gate G1) failed (docs/spec/conformance/
// heldout-scorer.md, "The last draw").
const heldKnownError = "±1"

// printHeldOut prints each role's held-out score, out of 10, with the
// scorer's known error. An arm that played a case whose replayed act is
// not the one that wrote its fault (apart, reference.yaml's
// `act-not-fault`) gets a second line: its score without those cases.
func printHeldOut(out io.Writer, rows []heldRow, apart map[string]bool) {
	scores := heldOutScores(rows)
	if len(scores) == 0 {
		return
	}
	var kept []heldRow
	played := map[heldKey]map[string]bool{}
	for _, r := range rows {
		if !apart[r.kase] {
			kept = append(kept, r)
			continue
		}
		role, _, _ := strings.Cut(r.kase, "/")
		k := heldKey{role, r.version, r.agent, r.run == ""}
		if played[k] == nil {
			played[k] = map[string]bool{}
		}
		played[k][r.kase] = true
	}
	without := heldOutScores(kept)
	keys := make([]heldKey, 0, len(scores))
	for k := range scores {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
	_, _ = fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "held-out role\tworkline\tagent\truns\tscore /10\tstd dev (sample)\tstd dev (population)\teach run\t")
	line := func(label string, k heldKey, s heldScore) {
		runs, sample, population, each := fmt.Sprint(len(s.runs)), fmt.Sprintf("%.2f", s.sample), fmt.Sprintf("%.2f", s.population), ""
		score := fmt.Sprintf("%.2f %s", s.mean, heldKnownError)
		if k.runless {
			runs, sample, population, each = "not told apart", "-", "-", "rows with no run id"
		} else {
			parts := make([]string, len(s.runs))
			for i, r := range s.runs {
				parts[i] = fmt.Sprintf("%.2f", r)
			}
			each = strings.Join(parts, " ")
			if len(s.unscored) > 0 {
				each = strings.TrimSpace(each + fmt.Sprintf(" (not counted, no case scored: %s)", strings.Join(s.unscored, ", ")))
			}
			if len(s.runs) == 0 {
				score, sample, population = "-", "-", "-"
			}
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t\n", label, k.version, k.agent, runs, score, sample, population, each)
	}
	for _, k := range keys {
		line(k.role, k, scores[k])
		if n := len(played[k]); n > 0 {
			line(fmt.Sprintf("%s without %d act-not-fault", k.role, n), k, without[k])
		}
	}
	_ = w.Flush()
}

// actNotFault are the held-out cases whose reference says their replayed
// act is not the one that wrote the fault the points name
// (`act-not-fault`, docs/spec/conformance/heldout.md): read from the
// reference.yaml beside the results read, else the repository's. None
// when neither is found; none, and said on stderr, when it does not read.
func actNotFault(results string) map[string]bool {
	for _, p := range []string{filepath.Join(filepath.Dir(results), "heldout", "reference.yaml"), "tests/evaluation/heldout/reference.yaml"} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var refs map[string]struct {
			ActNotFault string `yaml:"act-not-fault"`
		}
		if err := yaml.Unmarshal(data, &refs); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v: no score without the act-not-fault cases\n", p, err)
			return nil
		}
		apart := map[string]bool{}
		for name, r := range refs {
			if r.ActNotFault != "" {
				apart[name] = true
			}
		}
		return apart
	}
	return nil
}
