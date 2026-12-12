package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// Given a developer change judged on two days, when tallied by day, then
// each day has its own row, accepted the judged not sent back.
func TestTallyByDay(t *testing.T) {
	changes := []change{
		{Role: "developer", Number: 1, Closed: at("2026-12-01T10:00:00Z"), Merged: true},
		{Role: "developer", Number: 2, Closed: at("2026-12-02T10:00:00Z"), Merged: true,
			Commits: []commit{{At: at("2026-12-02T08:00:00Z")}, {At: at("2026-12-02T09:30:00Z")}}, Persons: []time.Time{at("2026-12-02T09:00:00Z")}},
	}
	got := tally(changes, nil, since, until, dayOf)
	want := []row{
		{Role: "developer", From: at("2026-12-01T00:00:00Z"), Judged: 1},
		{Role: "developer", From: at("2026-12-02T00:00:00Z"), Judged: 1, SentBack: 1},
	}
	if !reflect.DeepEqual(got, want) || got[0].Accepted() != 1 || got[1].Accepted() != 0 {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given the developer's changes opened, 2 saying Part of, a tester's
// Draft and a person's branch, when read and tallied, then the day shows
// Part of 2 of 3.
func TestOpenedPartOf(t *testing.T) {
	pr := func(branch, body string) json.RawMessage {
		data, _ := json.Marshal(map[string]string{"headRefName": branch, "createdAt": "2026-12-01T10:00:00Z", "body": body})
		return data
	}
	open, err := readOpened([]json.RawMessage{
		pr("workline/developer/1", "Part of #1\n\nmore"), pr("workline/developer/2", "part of: #2"),
		pr("workline/developer/3", "Closes #3"), pr("workline/tester/issue-4", "Part of #4"), pr("fix-typo", "Part of #5"),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := lineTally(open, nil, nil, since, until, dayOf)
	if len(got) != 1 || got[0].Opened != 3 || got[0].PartOf != 2 {
		t.Errorf("got %+v", got)
	}
}

// Given an issue blocked by the line, a person's answer, then blocked
// again by the line, and another blocked again with no person's word
// between, when read, then one block of three came after a person's
// answer; a block a person set is not counted, but starts again.
func TestBlocksAfterAnswer(t *testing.T) {
	ev := func(typ, who, kind, when string) map[string]any {
		a := map[string]string{"__typename": kind, "login": who}
		e := map[string]any{"__typename": typ, "createdAt": when, "label": map[string]string{"name": "workline:blocked"}}
		if typ == "IssueComment" {
			e["author"] = a
		} else {
			e["actor"] = a
		}
		return e
	}
	issue := func(n int, events ...map[string]any) json.RawMessage {
		data, _ := json.Marshal(map[string]any{"number": n, "timelineItems": map[string]any{"nodes": events}})
		return data
	}
	got, err := readBlocks([]json.RawMessage{
		issue(1, ev("LabeledEvent", "workline-jn0v", "Bot", "2026-12-01T09:00:00Z"),
			ev("IssueComment", "ann", "User", "2026-12-01T10:00:00Z"),
			ev("IssueComment", "workline-jn0v", "Bot", "2026-12-01T10:30:00Z"),
			ev("LabeledEvent", "workline-jn0v", "Bot", "2026-12-01T11:00:00Z")),
		issue(2, ev("IssueComment", "ann", "User", "2026-12-01T08:00:00Z"),
			ev("LabeledEvent", "ann", "User", "2026-12-01T09:00:00Z"),
			ev("LabeledEvent", "workline-jn0v", "Bot", "2026-12-02T09:00:00Z")),
	}, "workline:blocked")
	if err != nil {
		t.Fatal(err)
	}
	want := []block{{1, at("2026-12-01T09:00:00Z"), false}, {1, at("2026-12-01T11:00:00Z"), true}, {2, at("2026-12-02T09:00:00Z"), false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given the tester's replies on its Draft's threads, one kept, one
// rewritten, one lacking code, two refused, one settle, and a reviewer's
// comment, when read, then 5 answers, 2 landed.
func TestAnswersLanded(t *testing.T) {
	act := func(a string) string {
		return "The test stays.\n\n" + testmark.Answered{Act: a, Test: "x"}.Line() + "\n" + testmark.AnswerMark
	}
	bodies := []string{
		act("kept"), act("rewritten"), act(testmark.LacksCode),
		testmark.RefusedWord + ": no reason.\n\n" + testmark.AnswerMark,
		testersRefused + " (`no-reason`): x\n\n" + testmark.AnswerMark,
		"The product owner settles.\n\n" + testmark.AnswerMark + "\n" + testmark.SettleMark,
		"**The reviewer** objects to this test.",
	}
	var comments []map[string]string
	for i, b := range bodies {
		comments = append(comments, map[string]string{"createdAt": "2026-12-01T1" + strconv.Itoa(i) + ":00:00Z", "body": b})
	}
	data, _ := json.Marshal(map[string]any{"reviewThreads": map[string]any{"nodes": []any{map[string]any{"comments": map[string]any{"nodes": comments}}}}})
	got, err := readAnswers([]json.RawMessage{data})
	if err != nil {
		t.Fatal(err)
	}
	rows := lineTally(nil, nil, got, since, until, dayOf)
	if len(rows) != 1 || rows[0].Answers != 5 || rows[0].Landed != 2 {
		t.Errorf("got %+v, rows %+v", got, rows)
	}
}

// Given the line's facts, when written, then one line a day under its
// header, raw counts only.
func TestWriteLine(t *testing.T) {
	var b bytes.Buffer
	_ = writeLine(&b, "day", []lineRow{{From: since, Opened: 3, PartOf: 2, Blocks: 3, Again: 1, Answers: 4, Landed: 2}})
	want := "day         developer opened  Part of  blocks  after a person's answer  objection answers  landed\n" +
		"2026-11-30  3                 2        3       1                        4                  2\n"
	if b.String() != want {
		t.Errorf("got\n%q\nwant\n%q", b.String(), want)
	}
}
