package main

// Before finds, for a role's held-out cases, the runs recorded in
// results.tsv with the fingerprint they have now, pooled, and lists the
// cases left to measure (docs/spec/conformance/heldout.md, "A measure
// reused").
//
//	go run ./tests/evaluation/summary before [-C dir] [-eval spec] [-judge spec] [-set KEY=VALUE]... [-rows file] <role> [results.tsv]

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/JN0V/workline/tests/evaluation/fingerprint"
)

// measureRuns is how many runs measure or compare a role, the owner's
// rule of 2026-12-06 (docs/spec/conformance/heldout.md, "Played").
const measureRuns = 3

// Why a case has no row of its fingerprint, when no part is to name.
const (
	neverRecorded = "never recorded"
	unscored      = "unscored"       // rows of its fingerprint, none scored
	noFingerprint = "no fingerprint" // its rows were written before the column
)

type beforeOpts struct {
	dir, role, results, rows, cli string
	env                           []string
}

type settingsFlag []string

func (s *settingsFlag) String() string { return strings.Join(*s, " ") }
func (s *settingsFlag) Set(v string) error {
	k, _, ok := strings.Cut(v, "=")
	if !ok || !fingerprint.Setting(k) {
		return fmt.Errorf("%q: a WORKLINE_* setting of the measure, as KEY=VALUE (not where its rows go)", v)
	}
	*s = append(*s, v)
	return nil
}

func beforeArgs(args []string) (beforeOpts, error) {
	var o beforeOpts
	var set settingsFlag
	fs := flag.NewFlagSet("before", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.dir, "C", ".", "the checkout measured")
	eval := fs.String("eval", "claude", "WORKLINE_EVAL, the agent asked")
	judge := fs.String("judge", "claude:opus", "WORKLINE_JUDGE, the judge asked")
	fs.Var(&set, "set", "another setting of the measure, KEY=VALUE")
	fs.StringVar(&o.rows, "rows", "", "where to write the rows reused")
	fs.StringVar(&o.cli, "cli", "", "the claude CLI's version; by default eval-replay.yml's pin; none: no CLI recorded")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	switch fs.NArg() {
	case 1:
		o.results = filepath.Join(o.dir, "tests", "evaluation", "results.tsv")
	case 2:
		o.results = fs.Arg(1)
	default:
		return o, errors.New("before [-C dir] [-eval spec] [-judge spec] [-set KEY=VALUE]... [-rows file] <role> [results.tsv]")
	}
	o.role = fs.Arg(0)
	o.env = append([]string{"WORKLINE_EVAL=" + *eval, "WORKLINE_JUDGE=" + *judge}, set...)
	return o, nil
}

func runBefore(args []string, w io.Writer) error {
	o, err := beforeArgs(args)
	if err != nil {
		return err
	}
	if o.cli == "" && (strings.HasPrefix(o.env[0], "WORKLINE_EVAL=claude") || strings.HasPrefix(o.env[1], "WORKLINE_JUDGE=claude")) {
		if o.cli, err = fingerprint.PinnedCLI(o.dir); err != nil {
			return fmt.Errorf("the claude CLI a measure plays with: %v; give -cli", err)
		}
	}
	if o.cli == "none" { // rows recorded before the CLI was
		o.cli = ""
	}
	set, err := fingerprint.New(o.dir, o.env, o.cli)
	if err != nil {
		return err
	}
	cases, err := set.Played(o.role)
	if err != nil {
		return err
	}
	want := map[string]fingerprint.Parts{}
	for _, c := range cases {
		if want[c], err = set.Case(c); err != nil {
			return err
		}
	}
	f, err := os.Open(o.results)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	rep, err := reuse(want, f)
	if err != nil {
		return err
	}
	printBefore(w, o.role, rep)
	if o.rows == "" {
		return nil
	}
	out, err := os.Create(o.rows)
	if err != nil {
		return err
	}
	if err := writeRows(out, rep); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// beforeCase is a case's recorded measure under its fingerprint.
type beforeCase struct {
	kase   string
	want   fingerprint.Parts
	runs   map[string]float64 // run → score out of 10
	differ []string           // none recorded: the parts the last row's fingerprint moved, or why none reads
	models map[string]bool    // the models its rows reused name, the judge's too
}

type beforeReport struct {
	cases []beforeCase
	head  []string
	rows  [][]string // the rows reused, as recorded
}

// reuse reads results.tsv's held-out rows and keeps, per case, those
// recorded with the case's fingerprint now.
func reuse(want map[string]fingerprint.Parts, results io.Reader) (beforeReport, error) {
	r := csv.NewReader(results)
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = '\t', true, -1
	all, err := r.ReadAll()
	if err != nil {
		return beforeReport{}, err
	}
	if len(all) == 0 || !has(all[0], "case") {
		return beforeReport{}, errors.New("results: no header")
	}
	rep := beforeReport{head: all[0]}
	col := map[string]int{}
	for i, h := range rep.head {
		col[h] = i
	}
	last := map[string][2]string{} // case → the date and fingerprint of its last row of another fingerprint
	matched := map[string]bool{}
	models := map[string]map[string]bool{} // case → the models its matched rows name
	for _, row := range all[1:] {
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		kase := get("case")
		p, ok := want[kase]
		if !ok || !strings.HasPrefix(get("measure"), "heldout") {
			continue
		}
		if got, ok := fingerprint.Parse(get("fingerprint")); ok && got == p {
			rep.rows, matched[kase] = append(rep.rows, row), true
			if models[kase] == nil {
				models[kase] = map[string]bool{}
			}
			for _, m := range append(strings.Split(get("models"), ">"), strings.Fields(get("judge"))...) {
				if m = strings.TrimSpace(m); m != "" && !strings.HasPrefix(m, "(") {
					models[kase][m] = true
				}
			}
			continue
		}
		if l, seen := last[kase]; !seen || get("date") >= l[0] {
			last[kase] = [2]string{get("date"), get("fingerprint")}
		}
	}
	var kept strings.Builder
	if err := writeRows(&kept, rep); err != nil {
		return rep, err
	}
	arm, err := readArm(strings.NewReader(kept.String()))
	if err != nil {
		return rep, err
	}
	refused := map[string]bool{}
	for kase, p := range want {
		c := beforeCase{kase: kase, want: p, runs: arm[kase], models: models[kase]}
		if d := releases(c.models); len(d) > 0 && len(c.runs) > 0 {
			c.runs, c.differ, refused[kase] = nil, []string{modelsDiffer + strings.Join(d, ", ")}, true
		}
		if len(c.runs) == 0 && c.differ == nil {
			l, seen := last[kase]
			got, ok := fingerprint.Parse(l[1])
			switch {
			case matched[kase]:
				c.differ = []string{unscored}
			case !seen:
				c.differ = []string{neverRecorded}
			case !ok:
				c.differ = []string{noFingerprint}
			default:
				c.differ = p.Differ(got)
			}
		}
		rep.cases = append(rep.cases, c)
	}
	sort.Slice(rep.cases, func(i, j int) bool { return rep.cases[i].kase < rep.cases[j].kase })
	if len(refused) > 0 { // its rows are no baseline either
		head := map[string]int{}
		for i, h := range rep.head {
			head[h] = i
		}
		kept := rep.rows[:0]
		for _, row := range rep.rows {
			if i, ok := head["case"]; !ok || i >= len(row) || !refused[strings.TrimSpace(row[i])] {
				kept = append(kept, row)
			}
		}
		rep.rows = kept
	}
	return rep, nil
}

const modelsDiffer = "models differ: "

// versioned splits a model's name into its family and release:
// claude-opus-5-5 is claude-opus at 5-5.
var versioned = regexp.MustCompile(`^(.*?)-([0-9]+(?:[-.][0-9]+)*)$`)

// releases are the models of one family named at two releases or more,
// sorted: the same alias answering with another model. Runs on both are
// not one measure; a run that asked fewer models (no verifier) is.
func releases(models map[string]bool) []string {
	byFamily := map[string][]string{}
	for m := range models {
		family := m
		if v := versioned.FindStringSubmatch(m); v != nil {
			family = v[1]
		}
		byFamily[family] = append(byFamily[family], m)
	}
	var d []string
	for _, ms := range byFamily {
		if len(ms) > 1 {
			d = append(d, ms...)
		}
	}
	sort.Strings(d)
	return d
}

func writeRows(w io.Writer, rep beforeReport) error {
	cw := csv.NewWriter(w)
	cw.Comma = '\t'
	head := rep.head
	if head == nil {
		head = resultsHeader
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, row := range rep.rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// printBefore prints a line a case (runs, mean out of 10, why none, its
// fingerprint), then what is reused and what is left to measure.
func printBefore(w io.Writer, role string, rep beforeReport) {
	_, _ = fmt.Fprintf(w, "%s: %d cases played\ncase\truns\tmean\tnot recorded\tfingerprint\n", role, len(rep.cases))
	var means []float64
	var short []string
	for _, c := range rep.cases {
		m, why := "-", ""
		if len(c.runs) > 0 {
			m = fmt.Sprintf("%.2f", mean(values(c.runs)))
		} else {
			why = strings.Join(c.differ, ", ")
			if d := c.differ[0]; d != neverRecorded && d != noFingerprint && d != unscored && !strings.HasPrefix(d, modelsDiffer) {
				why += " moved"
			}
		}
		_, _ = fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\n", c.kase, len(c.runs), m, why, c.want)
		if len(c.runs) >= measureRuns {
			means = append(means, mean(values(c.runs)))
		} else {
			short = append(short, fmt.Sprintf("%s:%d", strings.TrimPrefix(c.kase, role+"/"), measureRuns-len(c.runs)))
		}
	}
	all := map[string]bool{}
	for _, c := range rep.cases {
		if len(c.runs) > 0 {
			for m := range c.models {
				all[m] = true
			}
		}
	}
	if d := releases(all); len(d) > 0 {
		_, _ = fmt.Fprintf(w, "Not pooled: the cases' models differ (%s): no case reused.\n", strings.Join(d, ", "))
		means, short = nil, nil
		for _, c := range rep.cases {
			short = append(short, fmt.Sprintf("%s:%d", strings.TrimPrefix(c.kase, role+"/"), measureRuns))
		}
	} else if len(all) > 0 {
		_, _ = fmt.Fprintf(w, "Models reused: %s.\n", strings.Join(sortedKeys(all), ", "))
	}
	if len(short) == 0 {
		_, _ = fmt.Fprintf(w, "Reused whole: %.2f of 10 over %d cases (±1): no measure needed.\n", mean(means), len(means))
		return
	}
	if len(means) > 0 {
		_, _ = fmt.Fprintf(w, "Reused: %d of %d cases with %d runs or more: %.2f of 10 over them (±1).\n", len(means), len(rep.cases), measureRuns, mean(means))
	} else {
		_, _ = fmt.Fprintf(w, "Reused: 0 of %d cases with %d runs or more.\n", len(rep.cases), measureRuns)
	}
	names, more, same := make([]string, len(short)), make([]string, len(short)), true
	for i, s := range short {
		n, k, _ := strings.Cut(s, ":")
		names[i], more[i], same = n, n+" "+k, same && strings.HasSuffix(short[0], ":"+k)
	}
	add := "runs to add: " + strings.Join(more, ", ")
	if same {
		_, k, _ := strings.Cut(short[0], ":")
		add = k + " runs each"
	}
	_, _ = fmt.Fprintf(w, "To measure: %d cases: TestHeldOut/%s/^(%s)$ (%s)\n", len(short), role, strings.Join(names, "|"), add)
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
