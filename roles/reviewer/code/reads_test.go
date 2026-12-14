package reviewer

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/runner/judgemark"
)

// What a judge reads (ADR-0045): from git at the commit, within the lines
// left; a name by its definition, nearest first; a word's places, at most
// 50; a path outside, untracked, or past its end refused, said.
func TestServe(t *testing.T) {
	var many strings.Builder
	for i := range grepMax + 1 {
		fmt.Fprintf(&many, "var total%d = total\n", i)
	}
	repo := gitRepo(t, map[string]string{"calc/calc.go": calcGo, "calc/sum.go": sumGo, "other/sum.go": "package other\n\nfunc sum() {}\n", "wide.go": "package wide\n\nvar total = 1\n" + many.String(),
		"a/x.go": "package a\n\nfunc Shared() {}\n", "b/x.go": "package b\n\nfunc Shared() {}\n", "c/x.go": "package c\n\nfunc Shared() {}\n"})
	head := strings.TrimSpace(must(gitcmd.Output(repo, "rev-parse", "HEAD")))

	rd := serve(repo, head, "calc/calc.go", []judgemark.Read{{Name: "sum"}, {Path: "calc/calc.go", Lines: "3-11"}}, 12, 400)
	if !strings.Contains(rd.Served, "### calc/sum.go, lines 3 to 10: `sum`, read") || !strings.Contains(rd.Served, "6  \tfor _, v := range values[1:] {") {
		t.Errorf("a name is read where its file's folder defines it:\n%s", rd.Served)
	}
	if !strings.Contains(rd.Served, "### calc/calc.go, lines 3 to 6: read") || !strings.Contains(rd.Served, "calc/calc.go: lines 7 to 11 not read: past judge-read-lines-max (400)") || rd.Lines != 12 {
		t.Errorf("past the lines left, a read is cut, the rest named (%d lines):\n%s", rd.Lines, rd.Served)
	}
	if len(rd.Shown) != 2 || rd.Shown[1] != (seen{"calc/calc.go", 3, 6}) {
		t.Errorf("what was read is kept, to find a no's quote in: %v", rd.Shown)
	}

	rd = serve(repo, head, "calc/calc.go", []judgemark.Read{{Path: "../x.go"}, {Path: "/etc/passwd"}, {Path: "notes.txt"}, {Path: "calc"}, {Path: "calc/sum.go", Lines: "40-50"}, {Path: "calc/sum.go", Lines: "ten"}, {Why: "nothing"}}, 400, 400)
	for _, want := range []string{"Not read: ../x.go: outside the repository.", "Not read: /etc/passwd: outside the repository.",
		"Not read: notes.txt: not a file the repository tracks at", "Not read: calc: not a file the repository tracks at",
		"Not read: calc/sum.go:40-50: past its end (12 lines).", "Not read: calc/sum.go:ten: its lines do not read",
		"Not read: nothing named: a read names a path, a name or a word to grep."} {
		if !strings.Contains(rd.Served, want) {
			t.Errorf("refused, said: %q not in\n%s", want, rd.Served)
		}
	}
	if rd.Lines != 0 || len(rd.Refused) != 7 {
		t.Errorf("nothing read: %d lines, %v", rd.Lines, rd.Refused)
	}

	rd = serve(repo, head, "calc/calc.go", []judgemark.Read{{Grep: "total"}, {Grep: "values"}, {Grep: "nowhere_said"}, {Name: "Nowhere"}}, 400, 400)
	if !strings.Contains(rd.Served, "Not read: grep `total`: written in 55 places, past 50") || !strings.Contains(rd.Served, "### grep `values`: ") ||
		!strings.Contains(rd.Served, "calc/sum.go:6: for _, v := range values[1:] {") || !strings.Contains(rd.Served, "Not read: grep `nowhere_said`: written nowhere at") ||
		!strings.Contains(rd.Served, "Not read: `Nowhere`: no definition found at") {
		t.Errorf("a word's places, at most 50; none, said:\n%s", rd.Served)
	}

	rd = serve(repo, head, "wide.go", []judgemark.Read{{Name: "Shared"}, {Name: "sum"}, {Name: "calc.Mean()"}}, 400, 400)
	if !strings.Contains(rd.Served, "Not read: `Shared`: defined in too many places to tell which") ||
		!strings.Contains(rd.Served, "Not read: `sum`: no definition found") || !strings.Contains(rd.Served, "### calc/calc.go, lines 3 to 6: `Mean`, read") {
		t.Errorf("a name defined far away in many places is refused, an unexported one is not seen from another folder, a qualified one is read:\n%s", rd.Served)
	}
}

func must(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}

// A no stands on its quote, found again at the commit in what the judge
// was shown or read; else it is not found, said why.
func TestQuoted(t *testing.T) {
	repo := gitRepo(t, map[string]string{"calc/calc.go": calcGo, "calc/sum.go": sumGo})
	head := strings.TrimSpace(must(gitcmd.Output(repo, "rev-parse", "HEAD")))
	st := state{Head: head, Issues: []ClosedIssue{{ID: 4, Text: "## Need\n\nThe mean of every value."}}}
	r := reading{Material: "### calc/calc.go, lines 3 to 6: `Mean`\n\n```diff\n+++ b/calc/sum.go\n@@ -1,2 +4,2 @@\n```\n"}
	for _, c := range []struct {
		q          judgemark.Quote
		where, why string
	}{
		{judgemark.Quote{Path: "calc/calc.go", Text: "return sum(values) /\n len(values)"}, "calc/calc.go:5", ""},
		{judgemark.Quote{Path: "./calc/sum.go", Text: "func sum(values []int) int {"}, "calc/sum.go:4", ""},
		{judgemark.Quote{Path: "#4", Text: "The mean of every value."}, "#4", ""},
		{judgemark.Quote{Path: "calc/sum.go", Text: "for _, v := range values[1:] {"}, "", "its quote, at calc/sum.go:6, is not in what it was shown or read"},
		{judgemark.Quote{Path: "calc/calc.go", Text: "if len(values) == 0"}, "", "its quote is not found in calc/calc.go at "},
		{judgemark.Quote{Path: "calc/none.go", Text: "x"}, "", "its quote names calc/none.go, not a file at "},
		{judgemark.Quote{Path: "#5", Text: "x"}, "", "its quote names #5, not an issue the change closes"},
		{judgemark.Quote{Path: "calc/calc.go"}, "", "it quotes no line"},
	} {
		where, why := r.quoted(repo, st, &c.q)
		if where != c.where || !strings.HasPrefix(why, c.why) || (c.why == "") != (why == "") {
			t.Errorf("%+v: %q %q, want %q %q", c.q, where, why, c.where, c.why)
		}
	}
	r.Rounds = []readRound{{Shown: []seen{{"calc/sum.go", 6, 6}}}}
	if where, why := r.quoted(repo, st, &judgemark.Quote{Path: "calc/sum.go", Text: "for _, v := range values[1:] {"}); where != "calc/sum.go:6" || why != "" {
		t.Errorf("a quote from what the judge read is found: %q %q", where, why)
	}
	if _, why := r.quoted(repo, st, nil); why != "it quotes no line" {
		t.Errorf("a no with no quote: %q", why)
	}
}

// What a judge reads is bounded by its rounds and its lines, said in the
// question it is asked.
func TestReadingLeft(t *testing.T) {
	s := Settings{JudgeReadRounds: 2, JudgeReadMax: 400}
	r := reading{Rounds: []readRound{{Lines: 150}}}
	if rounds, lines := r.left(s); rounds != 1 || lines != 250 {
		t.Errorf("left: %d rounds, %d lines", rounds, lines)
	}
	if got := r.said(); got != "" {
		t.Errorf("nothing asked, nothing said: %q", got)
	}
	r.Rounds[0].Asked = []judgemark.Read{{Name: "sum"}, {Path: "a.go", Lines: "1-3"}}
	if got := r.said(); got != ", having read `sum`, a.go:1-3" {
		t.Errorf("what it read, said: %q", got)
	}
	for in, want := range map[string][2]int{"": {1, 12}, "4": {4, 4}, "4-90": {4, 12}, "40-50": {40, 12}} {
		if from, to, ok := lineRange(in, 12); !ok || from != want[0] || to != want[1] {
			t.Errorf("lines %q: %d-%d %v", in, from, to, ok)
		}
	}
	for _, in := range []string{"0-3", "9-3", "x", "3-x"} {
		if _, _, ok := lineRange(in, 12); ok {
			t.Errorf("lines %q read", in)
		}
	}
}

// JudgeReading asks a question in process as a run does (ADR-0045): a
// read served at the commit, asked again; a no dropping the finding only
// on a quote found again in what was shown or read; unsure, a no
// unquoted, a read past the caps, each shown not verified.
func TestJudgeReading(t *testing.T) {
	repo := gitRepo(t, map[string]string{"calc/calc.go": calcGo, "calc/sum.go": sumGo})
	head := strings.TrimSpace(must(gitcmd.Output(repo, "rev-parse", "HEAD")))
	material := "## The finding\n\nMean leaves out the first value.\n\n## calc/calc.go, lines 3 to 6\n" // as before #127: ##
	no := func(path, text string) judgemark.Answer {
		return judgemark.Answer{Why: "it adds every value", Quote: &judgemark.Quote{Path: path, Text: text}}
	}
	for _, c := range []struct {
		name    string
		answers []judgemark.Answer
		said    string
		shown   string
		rounds  int
	}{
		{"read then no, quoting what it read", []judgemark.Answer{{Reads: []judgemark.Read{{Name: "sum"}}}, no("calc/sum.go", "for _, v := range values[1:] {")}, "no", "dropped", 1},
		{"no, quoting what it was shown", []judgemark.Answer{no("calc/calc.go", "return sum(values) / len(values)")}, "no", "dropped", 0},
		{"no, quoting what it never saw", []judgemark.Answer{no("calc/sum.go", "total := 0")}, "no", "not verified: the judge said no (judge-no-unquoted): its quote, at calc/sum.go:5", 0},
		{"yes", []judgemark.Answer{{Yes: true, Why: "it fails"}}, "yes", "verified", 0},
		{"unsure", []judgemark.Answer{{Unsure: true, Why: "cannot tell"}}, "unsure", "not verified: the judge cannot tell (judge-unsure): cannot tell", 0},
		{"reads past its rounds", []judgemark.Answer{{Reads: []judgemark.Read{{Name: "sum"}}}, {Reads: []judgemark.Read{{Name: "Mean"}}}, {Reads: []judgemark.Read{{Name: "Report"}}}}, "unsure", "not verified: the judge cannot tell (judge-unsure): it asked to read again, no read left", 2},
	} {
		var materials []string
		calls := 0
		j := JudgeReading(repo, head, "Does it fail?", material, "calc/calc.go", 2, 400, func(q, m string) (judgemark.Answer, error) {
			materials = append(materials, m)
			a := c.answers[calls]
			a.Call.TokensIn = 100
			calls++
			return a, nil
		})
		if j.Said != c.said || !strings.HasPrefix(j.Shown, c.shown) || j.Rounds != c.rounds || len(j.Calls) != calls || calls != len(c.answers) {
			t.Errorf("%s: %+v", c.name, j)
		}
		if c.rounds > 0 && (!strings.Contains(materials[1], "## What you read, round 1") || !strings.Contains(materials[1], "func sum(values []int) int {") || j.Asked[0] != "`sum`") {
			t.Errorf("%s: asked again with what it read: %v\n%s", c.name, j.Asked, materials[1])
		}
		if !strings.Contains(materials[0], "You may ask to read the repository as it reads at") {
			t.Errorf("%s: the first question says it may read:\n%s", c.name, materials[0])
		}
	}
	if j := JudgeReading(repo, head, "q", material, "calc/calc.go", 2, 400, func(q, m string) (judgemark.Answer, error) {
		return judgemark.Answer{}, fmt.Errorf("the agent is gone")
	}); j.Said != "" || j.Shown != "not verified: the agent is gone" || len(j.Calls) != 1 {
		t.Errorf("no answer: %+v", j)
	}
}
