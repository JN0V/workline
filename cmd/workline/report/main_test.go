package report

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/checks/gate"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
)

// A finding the gates found main gained stays listed while main holds
// it, read back from the issue's own marker; once gone, it leaves the
// issue. A doc's finding counted otherwise is the same finding.
func TestMainIssueKeepsWhatMainHolds(t *testing.T) {
	gateStep := func(present []string, found ...gate.Finding) states.Step {
		return states.Step{Name: "gate:merge", Status: verdict.Pass, Gate: &verdict.Verdict{Status: verdict.Pass},
			New: &gate.Added{Findings: found, Present: present}}
	}
	docs := func(n string) states.Step {
		return states.Step{Name: "documentalist", Status: verdict.Pass, Result: &runner.Result{
			Findings: []verdict.Finding{{Rule: "doc-too-long", Where: "docs/a.md", Message: n + " lines; the budget is 200"}}}}
	}
	first := &states.Result{Event: states.MainEvent, Main: &states.MainRun{Before: "aaaaaaa1", Head: "bbbbbbb2"},
		Steps: []states.Step{gateStep([]string{"fp1", "old"}, gate.Finding{Check: "lint", Rule: "godot", Path: "x.go", Line: 3, Fingerprint: "fp1"}), docs("250")}}
	body, changed, any := MainIssue(first, "")
	if !changed || !any || !strings.Contains(body, "`x.go:3` `lint/godot`") || !strings.Contains(body, "(since `bbbbbbb`)") {
		t.Fatalf("first run: changed %v, any %v:\n%s", changed, any, body)
	}
	// The count by kind on top, the lists folded.
	if !strings.HasPrefix(body, "**2 findings on the default branch**: 1 `lint/godot`, 1 `doc-too-long`.\n") ||
		strings.Count(body, "<details>") != 2 || strings.Count(body, "</details>") != 2 {
		t.Errorf("not the count by kind, then the lists folded:\n%s", body)
	}
	// The next merge adds nothing; the doc grew. Nothing new nor gone.
	next := &states.Result{Event: states.MainEvent, Main: &states.MainRun{Before: "bbbbbbb2", Head: "ccccccc3"},
		Steps: []states.Step{gateStep([]string{"fp1", "old"}), docs("260")}}
	again, changed, _ := MainIssue(next, body)
	if changed || !strings.Contains(again, "`x.go:3` `lint/godot`") || !strings.Contains(again, "(since `bbbbbbb`)") {
		t.Errorf("nothing new: changed %v:\n%s", changed, again)
	}
	// Fixed on main: gone from what it lists.
	fixed := &states.Result{Event: states.MainEvent, Main: &states.MainRun{Before: "ccccccc3", Head: "ddddddd4"},
		Steps: []states.Step{gateStep([]string{"old"}), docs("260")}}
	gone, changed, any := MainIssue(fixed, again)
	if !changed || !any || strings.Contains(gone, "godot") {
		t.Errorf("fixed: changed %v, any %v:\n%s", changed, any, gone)
	}
}

// The count by kind: the most first, alike in the order first found, main
// red said first; past mainShown entries, the rest counted.
func TestMainIssueCountsByKindAndCaps(t *testing.T) {
	e := func(rule string) mainEntry { return mainEntry{Rule: rule} }
	got := byKind([]mainEntry{e("lint/godot")}, []mainEntry{e("dead-link"), e("doc-too-long"), e("doc-too-long"), e("dead-link"), e("doc-too-long")}, true)
	if want := "main's run red, 3 `doc-too-long`, 2 `dead-link`, 1 `lint/godot`"; got != want {
		t.Errorf("byKind = %q, want %q", got, want)
	}
	if got := byKind(nil, []mainEntry{e("b"), e("a")}, false); got != "1 `b`, 1 `a`" {
		t.Errorf("a tie keeps the order found: %q", got)
	}
	if got := byKind(nil, nil, true); got != "main's run red" {
		t.Errorf("red with no finding listed: %q", got)
	}
	var findings []verdict.Finding
	for i := range mainShown + 5 {
		findings = append(findings, verdict.Finding{Rule: "doc-too-long", Where: fmt.Sprintf("docs/d%d.md", i), Message: "too long"})
	}
	r := &states.Result{Event: states.MainEvent, Main: &states.MainRun{Head: "h"}, Steps: []states.Step{{Name: "documentalist", Status: verdict.Pass,
		Result: &runner.Result{Findings: findings}}}}
	body, _, _ := MainIssue(r, "")
	if n := strings.Count(body, "\n- `docs/d"); n != mainShown || !strings.Contains(body, "- and 5 more, not listed here: the default branch's run lists every one, in its job's summary") ||
		!strings.HasPrefix(body, fmt.Sprintf("**%d findings on the default branch**: %d `doc-too-long`.", mainShown+5, mainShown+5)) {
		t.Errorf("listed %d of %d, the rest not counted:\n%s", n, mainShown+5, body[:min(len(body), 300)])
	}
}

// What a run wrote cannot close the marker it is read back from.
func TestMainIssueMarkerHoldsNoCommentEnd(t *testing.T) {
	r := &states.Result{Event: states.MainEvent, Main: &states.MainRun{Head: "h"}, Steps: []states.Step{{Name: "gate:merge",
		Status: verdict.Pass, Gate: &verdict.Verdict{Status: verdict.Pass},
		New: &gate.Added{Findings: []gate.Finding{{Check: "lint", Message: "a --> b <!-- c", Fingerprint: "f"}}, Present: []string{"f"}}}}}
	body, _, _ := MainIssue(r, "")
	_, marker, _ := strings.Cut(body, mainMarker)
	if strings.Count(marker, "-->") != 1 || readMainState(body).Gates[0].Message != "a --> b <!-- c" {
		t.Errorf("marker %q", marker)
	}
}

// A red main is counted once, on the run it turned red at, and kept a
// week (ADR-0051, cut 2): still red after the next merge counts nothing
// more; green, then red again, counts a second; past the week, gone.
func TestMainIssueCountsRedMainsAWeek(t *testing.T) {
	defer func(was func() time.Time) { today = was }(today)
	day := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	today = func() time.Time { return day }
	run := func(head string, red bool) *states.Result {
		s := states.Step{Name: "gate:merge", Status: verdict.Pass, Gate: &verdict.Verdict{Status: verdict.Pass}, New: &gate.Added{}}
		if red {
			s.Status, s.Gate = verdict.Block, &verdict.Verdict{Status: verdict.Block, Findings: []verdict.Finding{{Rule: "over-threshold", Where: "lint", Message: "1 new error finding"}}}
		}
		return &states.Result{Event: states.MainEvent, Main: &states.MainRun{Before: "before", Head: head}, Steps: []states.Step{s}}
	}
	body, _, _ := MainIssue(run("aaaaaaa1", true), "")
	if RedSince(body) != "aaaaaaa1" || !strings.Contains(body, "**Red 1 time in the 7 days to 2026-10-21**") {
		t.Fatalf("turned red: since %q:\n%s", RedSince(body), body)
	}
	body, _, _ = MainIssue(run("bbbbbbb2", true), body)
	if RedSince(body) != "aaaaaaa1" || !strings.Contains(body, "**Red 1 time in") {
		t.Errorf("still red, counted again: since %q:\n%s", RedSince(body), body)
	}
	body, _, _ = MainIssue(run("ccccccc3", false), body)
	if RedSince(body) != "" || !strings.Contains(body, "**Red 1 time in") {
		t.Errorf("green: since %q, the week's count lost:\n%s", RedSince(body), body)
	}
	body, _, _ = MainIssue(run("ddddddd4", true), body)
	if RedSince(body) != "ddddddd4" || !strings.Contains(body, "**Red 2 times in the 7 days to 2026-10-21**") {
		t.Errorf("red again: since %q:\n%s", RedSince(body), body)
	}
	day = day.Add(8 * 24 * time.Hour)
	body, _, _ = MainIssue(run("eeeeeee5", false), body)
	if strings.Contains(body, "**Red ") {
		t.Errorf("a week later, still counted:\n%s", body)
	}
}

// A display list says where the rest is
// Given the gates' findings main gained, past mainShown, some found by an
// earlier run and some by this one,
// When the issue lists them,
// Then the rest counted names the runs that found them, each at its
// commit, whose job's summary lists them.
func TestMainIssueGatesRestNamesTheRunsThatFoundThem(t *testing.T) {
	gates := func(head string, from, to int, present int) *states.Result {
		added := &gate.Added{}
		for i := from; i < to; i++ {
			added.Findings = append(added.Findings, gate.Finding{Check: "lint", Path: "a.go", Line: i + 1, Fingerprint: fmt.Sprint(i)})
		}
		for i := range present {
			added.Present = append(added.Present, fmt.Sprint(i))
		}
		return &states.Result{Event: states.MainEvent, Main: &states.MainRun{Head: head}, Steps: []states.Step{{Name: "gate:merge",
			Status: verdict.Pass, Gate: &verdict.Verdict{Status: verdict.Pass}, New: added}}}
	}
	first, _, _ := MainIssue(gates("aaaaaaa1", 0, mainShown+3, mainShown+3), "")
	body, _, _ := MainIssue(gates("bbbbbbb2", mainShown+3, mainShown+5, mainShown+5), first)
	want := "- and 5 more, not listed here: each is listed in the job's summary of the default branch's run that found it new, at `aaaaaaa`, `bbbbbbb`\n"
	if !strings.Contains(body, want) {
		t.Errorf("the gates' section lacks %q:\n%s", want, body[max(0, len(body)-800):])
	}
}
