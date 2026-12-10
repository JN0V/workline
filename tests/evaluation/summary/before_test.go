package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/JN0V/workline/tests/evaluation/fingerprint"
)

const (
	fpA  = "role=aaaaaaaa engine=eeeeeeee harness=hhhhhhhh case=0000000a settings=ssssssss"
	fpA2 = "role=aaaaaaaa engine=ffffffff harness=hhhhhhhh case=0000000a settings=ssssssss" // the engine moved since
	fpB  = "role=aaaaaaaa engine=eeeeeeee harness=hhhhhhhh case=0000000b settings=ssssssss"
	fpC  = "role=aaaaaaaa engine=eeeeeeee harness=hhhhhhhh case=0000000c settings=ssssssss"
	fpC2 = "role=aaaaaaaa engine=eeeeeeee harness=hhhhhhhh case=0000000d settings=ssssssss" // the case rebuilt since
)

func parts(t *testing.T, s string) fingerprint.Parts {
	t.Helper()
	p, ok := fingerprint.Parse(s)
	if !ok {
		t.Fatalf("not a fingerprint: %s", s)
	}
	return p
}

// beforeRows are results.tsv lines: date, case, score, measure, run,
// fingerprint, in the file's own header order.
func beforeRows(rows ...[6]string) string {
	var b strings.Builder
	b.WriteString(strings.Join(resultsHeader, "\t") + "\n")
	for _, r := range rows {
		f := make([]string, len(resultsHeader))
		for i, h := range resultsHeader {
			switch h {
			case "date":
				f[i] = r[0]
			case "case":
				f[i] = r[1]
			case "score":
				f[i] = r[2]
			case "measure":
				f[i] = r[3]
			case "run":
				f[i] = r[4]
			case "fingerprint":
				f[i] = r[5]
			case "agent":
				f[i] = "claude"
			}
		}
		b.WriteString(strings.Join(f, "\t") + "\n")
	}
	return b.String()
}

// A measure is reused for a case when a held-out row recorded the same
// fingerprint: its runs pooled across dispatches, the last row of a run
// counting; rows of another fingerprint, another measure or no
// fingerprint are not; a case none matches says which parts moved.
func TestBeforeReuses(t *testing.T) {
	want := map[string]fingerprint.Parts{
		"dev/a": parts(t, fpA), "dev/b": parts(t, fpB), "dev/c": parts(t, fpC), "dev/d": parts(t, fpA),
		"dev/e": parts(t, fpB),
	}
	in := beforeRows(
		[6]string{"2026-12-08T01", "dev/a", "1/2", "heldout", "100-1", fpA},
		[6]string{"2026-12-08T02", "dev/a", "2/2", "heldout", "100-2", fpA},
		[6]string{"2026-12-08T03", "dev/a", "0/2", "heldout", "100-2", fpA2},                               // another engine: not this measure
		[6]string{"2026-12-09T01", "dev/a", "2/2", "heldout", "200-1", strings.ReplaceAll(fpA, " ", "  ")}, // another dispatch, spaced apart: pooled
		[6]string{"2026-12-09T02", "dev/a", "0/2", "heldout", "200-1", fpA},                                // a rerun of that run: replaces it
		[6]string{"2026-12-08T01", "dev/b", "1/1", "heldout; split", "100-1", fpB},
		[6]string{"2026-12-08T01", "dev/b", "1/1", "", "100-1", fpB},               // not a held-out row
		[6]string{"2026-12-08T01", "scorer/dev/b", "1/1", "heldout", "100-1", fpB}, // the scorer's
		[6]string{"2026-12-08T01", "dev/c", "1/1", "heldout", "100-1", fpC2},
		[6]string{"2026-12-07T01", "dev/d", "1/1", "heldout", "90-1", ""},   // before fingerprints
		[6]string{"2026-12-08T01", "dev/e", "0/0", "heldout", "100-1", fpB}, // no judge asked
	)
	rep, err := reuse(want, strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]beforeCase{}
	for _, c := range rep.cases {
		got[c.kase] = c
	}
	if a := got["dev/a"]; len(a.runs) != 3 || !near(a.runs["100-1"], 5) || !near(a.runs["100-2"], 10) || !near(a.runs["200-1"], 0) {
		t.Errorf("dev/a: runs %v, want 100-1 5, 100-2 10, 200-1 0", a.runs)
	}
	if b := got["dev/b"]; len(b.runs) != 1 || !near(b.runs["100-1"], 10) {
		t.Errorf("dev/b: runs %v, want one run at 10", b.runs)
	}
	if c := got["dev/c"]; len(c.runs) != 0 || strings.Join(c.differ, ",") != "case" {
		t.Errorf("dev/c: runs %v, differ %v: want none, case", c.runs, c.differ)
	}
	if d := got["dev/d"]; len(d.runs) != 0 || strings.Join(d.differ, ",") != "no fingerprint" {
		t.Errorf("dev/d: runs %v, differ %v: want none, no fingerprint", d.runs, d.differ)
	}
	if e := got["dev/e"]; len(e.runs) != 0 || strings.Join(e.differ, ",") != "unscored" {
		t.Errorf("dev/e: runs %v, differ %v: want none, unscored", e.runs, e.differ)
	}
	if len(rep.rows) != 6 {
		t.Errorf("rows reused: %d, want dev/a's 4, dev/b's 1 and dev/e's", len(rep.rows))
	}

	var out bytes.Buffer
	printBefore(&out, "dev", rep)
	s := out.String()
	for _, w := range []string{
		"dev/a\t3\t5.00", "dev/b\t1\t10.00", "dev/c\t0\t-\tcase moved", "dev/d\t0\t-\tno fingerprint\t", "dev/e\t0\t-\tunscored\t",
		"Reused: 1 of 5 cases with 3 runs or more",
		"To measure: 4 cases: TestHeldOut/dev/^(b|c|d|e)$ (runs to add: b 2, c 3, d 3, e 3)",
	} {
		if !strings.Contains(s, w) {
			t.Errorf("the report lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "no measure needed") {
		t.Errorf("cases to measure, yet:\n%s", s)
	}

	// The rows kept read as a baseline for compare, the same scores.
	var kept bytes.Buffer
	if err := writeRows(&kept, rep); err != nil {
		t.Fatal(err)
	}
	base, err := readArm(&kept)
	if err != nil {
		t.Fatal(err)
	}
	if len(base) != 2 || len(base["dev/a"]) != 3 || !near(base["dev/b"]["100-1"], 10) {
		t.Errorf("the kept rows read back: %v", base)
	}
}

// Every case recorded with 3 runs or more: the role's score from them,
// and nothing to measure.
func TestBeforeWhole(t *testing.T) {
	want := map[string]fingerprint.Parts{"dev/a": parts(t, fpA), "dev/b": parts(t, fpB)}
	var rows [][6]string
	for i, run := range []string{"1", "2", "3"} {
		rows = append(rows, [6]string{"2026-12-08T0" + run, "dev/a", []string{"1/2", "2/2", "0/2"}[i], "heldout", "7-" + run, fpA})
		rows = append(rows, [6]string{"2026-12-08T0" + run, "dev/b", "1/1", "heldout", "7-" + run, fpB})
	}
	rep, err := reuse(want, strings.NewReader(beforeRows(rows...)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	printBefore(&out, "dev", rep)
	s := out.String()
	for _, w := range []string{"Reused whole: 7.50 of 10 over 2 cases (±1)", "no measure needed"} {
		if !strings.Contains(s, w) {
			t.Errorf("the report lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "To measure") {
		t.Errorf("nothing to measure, yet:\n%s", s)
	}
}

// modelRows are results.tsv lines with the models and judge that
// answered: case, run, score, models, judge.
func modelRows(fp string, rows ...[5]string) string {
	var b strings.Builder
	b.WriteString("date\tcase\tscore\tmeasure\trun\tfingerprint\tmodels\tjudge\n")
	for i, r := range rows {
		fmt.Fprintf(&b, "2026-12-08T%02d\t%s\t%s\theldout\t%s\t%s\t%s\t%s\n", i, r[0], r[2], r[1], fp, r[3], r[4])
	}
	return b.String()
}

// Rows of one fingerprint pool only when the models that answered are
// the same releases: a model's name answering with a new version (a
// release under `claude:opus`) is another agent. The models reused are
// said. A case's own rows apart: it is measured again; cases apart from
// each other: no score.
func TestBeforeModels(t *testing.T) {
	want := map[string]fingerprint.Parts{"dev/a": parts(t, fpA), "dev/b": parts(t, fpA)}
	same := modelRows(fpA,
		[5]string{"dev/a", "1", "1/1", "claude-sonnet-5-5>claude-opus-5-5", "claude-opus-5-5 (model)"},
		[5]string{"dev/a", "2", "1/1", "claude-sonnet-5-5", "claude-opus-5-5 (context)"}, // no verifier asked: fewer models, the same releases
		[5]string{"dev/a", "3", "0/1", "claude-sonnet-5-5>claude-opus-5-5", ""},
		[5]string{"dev/b", "1", "1/1", "claude-opus-5-5", "claude-opus-5-5 (model)"},
		[5]string{"dev/b", "2", "1/1", "claude-opus-5-5", "claude-opus-5-5 (model)"},
		[5]string{"dev/b", "3", "1/1", "claude-opus-5-5", "claude-opus-5-5 (model)"})
	rep, err := reuse(want, strings.NewReader(same))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	printBefore(&out, "dev", rep)
	for _, w := range []string{"Reused whole:", "Models reused: claude-opus-5-5, claude-sonnet-5-5"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("the report lacks %q:\n%s", w, out.String())
		}
	}

	for _, tc := range []struct{ name, rows, want, not string }{
		{"a case's runs on two releases of its agent", modelRows(fpA,
			[5]string{"dev/a", "1", "1/1", "claude-opus-5-5", ""},
			[5]string{"dev/a", "2", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/a", "3", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/b", "1", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/b", "2", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/b", "3", "1/1", "claude-opus-5-6", ""}),
			"dev/a\t0\t-\tmodels differ: claude-opus-5-5, claude-opus-5-6", "Reused whole"},
		{"a case's runs on two releases of its judge", modelRows(fpA,
			[5]string{"dev/a", "1", "1/1", "claude-sonnet-5-5", "claude-opus-5-5 (model)"},
			[5]string{"dev/a", "2", "1/1", "claude-sonnet-5-5", "claude-opus-5-6 (model)"},
			[5]string{"dev/a", "3", "1/1", "claude-sonnet-5-5", "claude-opus-5-6 (model)"}),
			"dev/a\t0\t-\tmodels differ: claude-opus-5-5, claude-opus-5-6", "Reused whole"},
		{"two cases on two releases", modelRows(fpA,
			[5]string{"dev/a", "1", "1/1", "claude-opus-5-5", ""},
			[5]string{"dev/a", "2", "1/1", "claude-opus-5-5", ""},
			[5]string{"dev/a", "3", "1/1", "claude-opus-5-5", ""},
			[5]string{"dev/b", "1", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/b", "2", "1/1", "claude-opus-5-6", ""},
			[5]string{"dev/b", "3", "1/1", "claude-opus-5-6", ""}),
			"Not pooled: the cases' models differ (claude-opus-5-5, claude-opus-5-6)", "Reused whole"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := reuse(want, strings.NewReader(tc.rows))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			printBefore(&out, "dev", rep)
			if s := out.String(); !strings.Contains(s, tc.want) || strings.Contains(s, tc.not) {
				t.Errorf("want %q and no %q:\n%s", tc.want, tc.not, s)
			}
		})
	}
}

func TestBeforeArgs(t *testing.T) {
	o, err := beforeArgs([]string{"-C", "/x", "-judge", "claude:fable", "-set", "WORKLINE_EVAL_REVIEWER={a: 1}", "-set", "WORKLINE_AI_WAITS=ready", "-rows", "r.tsv", "developer"})
	if err != nil {
		t.Fatal(err)
	}
	if o.dir != "/x" || o.role != "developer" || o.results != "/x/tests/evaluation/results.tsv" || o.rows != "r.tsv" ||
		strings.Join(o.env, " ") != "WORKLINE_EVAL=claude WORKLINE_JUDGE=claude:fable WORKLINE_EVAL_REVIEWER={a: 1} WORKLINE_AI_WAITS=ready" {
		t.Errorf("%+v", o)
	}
	if o, err := beforeArgs([]string{"tester", "other.tsv"}); err != nil || o.results != "other.tsv" || o.dir != "." {
		t.Errorf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{}, {"-set", "NOEQUALS", "tester"}, {"-set", "HOME=/x", "tester"}, {"-set", "WORKLINE_EVAL_RESULTS=/x", "tester"}, {"a", "b", "c"}} {
		if _, err := beforeArgs(bad); err == nil {
			t.Errorf("%q read", bad)
		}
	}
}
