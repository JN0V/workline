package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// weekly is tally by week.
func weekly(changes []change, ready []readied, since, until time.Time) []row {
	return tally(changes, ready, since, until, monday)
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

var (
	since = at("2026-11-30T00:00:00Z") // a Monday
	until = at("2026-12-14T00:00:00Z")
)

// Given four developer changes closed in one week, one sent back (a head
// after a person's comment), one merged with no word, one merged after a
// person's last word, one closed with no person's word, when counted,
// then the developer has 3 judged and 1 sent back.
func TestWeeklyDeveloperSentBack(t *testing.T) {
	changes := []change{
		{Role: "developer", Number: 1, Closed: at("2026-12-02T10:00:00Z"), Merged: true,
			Commits: []commit{{At: at("2026-12-01T08:00:00Z")}, {At: at("2026-12-01T20:00:00Z")}},
			Persons: []time.Time{at("2026-12-01T12:00:00Z")}},
		{Role: "developer", Number: 2, Closed: at("2026-12-03T10:00:00Z"), Merged: true,
			Commits: []commit{{At: at("2026-12-03T08:00:00Z")}}},
		{Role: "developer", Number: 3, Closed: at("2026-12-04T10:00:00Z"), Merged: true,
			Commits: []commit{{At: at("2026-12-03T08:00:00Z")}}, Persons: []time.Time{at("2026-12-04T09:00:00Z")}},
		{Role: "developer", Number: 4, Closed: at("2026-12-04T11:00:00Z"),
			Commits: []commit{{At: at("2026-12-03T08:00:00Z")}}},
	}
	got := weekly(changes, nil, since, until)
	want := []row{{Role: "developer", From: since, Judged: 3, SentBack: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given two developer changes sent back, the reviewer passing the head
// judged in one and blocking it in the other, when counted, then the
// reviewer has 2 judged and 1 sent back: the pass the person overruled.
func TestWeeklyReviewerOverruledPass(t *testing.T) {
	back := func(n int, verdict string) change {
		return change{Role: "developer", Number: n, Closed: at("2026-12-09T10:00:00Z"), Merged: true,
			Commits: []commit{{At: at("2026-12-08T08:00:00Z"), Verdict: verdict}, {At: at("2026-12-08T20:00:00Z"), Verdict: "success"}},
			Persons: []time.Time{at("2026-12-08T12:00:00Z")}}
	}
	got := weekly([]change{back(1, "success"), back(2, "failure")}, nil, since, until)
	want := []row{
		{Role: "developer", From: at("2026-12-07T00:00:00Z"), Judged: 2, SentBack: 2},
		{Role: "reviewer", From: at("2026-12-07T00:00:00Z"), Judged: 2, SentBack: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given three issues the line set ready, one undone by a person, and one
// before the window, when counted, then the product owner has 2 judged
// and 1 sent back.
func TestWeeklyProductOwnerUndone(t *testing.T) {
	ready := []readied{
		{Number: 1, At: at("2026-12-01T10:00:00Z"), Undone: true},
		{Number: 2, At: at("2026-12-02T10:00:00Z")},
		{Number: 3, At: at("2026-11-29T10:00:00Z"), Undone: true},
	}
	got := weekly(nil, ready, since, until)
	want := []row{{Role: "product-owner", From: since, Judged: 2, SentBack: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given a Sunday evening, when its week is asked, then it is the Monday
// before.
func TestMonday(t *testing.T) {
	if got := monday(at("2026-12-06T23:30:00Z")); !got.Equal(since) {
		t.Errorf("monday = %s, want %s", got, since)
	}
}

// Given a search's pull requests as GitHub answers, when read, then a
// tester's branch is a tester change, a person's comment counts and a
// bot's does not, the verdict is read per head, and a person's own
// branch is left out.
func TestReadChanges(t *testing.T) {
	nodes := []json.RawMessage{
		json.RawMessage(`{"number": 7, "headRefName": "workline/tester/issue-5", "merged": false, "closedAt": "2026-12-02T10:00:00Z",
			"comments": {"nodes": [{"createdAt": "2026-12-01T10:00:00Z", "author": {"__typename": "User", "login": "ann"}},
				{"createdAt": "2026-12-01T11:00:00Z", "author": {"__typename": "Bot", "login": "workline-jn0v"}}]},
			"commits": {"nodes": [{"commit": {"committedDate": "2026-12-01T09:00:00Z", "status": {"context": {"state": "SUCCESS"}}}},
				{"commit": {"committedDate": "2026-12-01T12:00:00Z", "status": null}}]}}`),
		json.RawMessage(`{"number": 8, "headRefName": "fix-typo", "merged": true, "closedAt": "2026-12-02T10:00:00Z",
			"comments": {"nodes": []}, "commits": {"nodes": []}}`),
	}
	got, err := readChanges(nodes)
	if err != nil {
		t.Fatal(err)
	}
	want := []change{{Role: "tester", Number: 7, Closed: at("2026-12-02T10:00:00Z"),
		Commits: []commit{{At: at("2026-12-01T09:00:00Z"), Verdict: "success"}, {At: at("2026-12-01T12:00:00Z")}},
		Persons: []time.Time{at("2026-12-01T10:00:00Z")}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given issues the line set ready, when a person takes off a kind label
// the line put before, then it is undone; when a person takes off a
// label the line put after, or the line takes off its own, then it is not.
func TestReadReadies(t *testing.T) {
	ev := func(kind, label, who, typ, when string) string {
		return `{"__typename": "` + kind + `", "createdAt": "` + when + `", "label": {"name": "` + label + `"}, "actor": {"__typename": "` + typ + `", "login": "` + who + `"}}`
	}
	issue := func(n string, events ...string) json.RawMessage {
		return json.RawMessage(`{"number": ` + n + `, "timelineItems": {"nodes": [` + strings.Join(events, ",") + `]}}`)
	}
	nodes := []json.RawMessage{
		issue("1",
			ev("LabeledEvent", "task", "workline-jn0v", "Bot", "2026-12-01T09:00:00Z"),
			ev("LabeledEvent", "workline:ready", "workline-jn0v", "Bot", "2026-12-01T10:00:00Z"),
			ev("UnlabeledEvent", "task", "ann", "User", "2026-12-02T10:00:00Z")),
		issue("2",
			ev("LabeledEvent", "workline:ready", "workline-jn0v", "Bot", "2026-12-01T10:00:00Z"),
			ev("UnlabeledEvent", "workline:ready", "workline-jn0v", "Bot", "2026-12-01T11:00:00Z"),
			ev("LabeledEvent", "workline:developing", "workline-jn0v", "Bot", "2026-12-01T11:00:00Z"),
			ev("UnlabeledEvent", "workline:developing", "ann", "User", "2026-12-02T10:00:00Z")),
	}
	got, err := readReadies(nodes, "workline:ready")
	if err != nil {
		t.Fatal(err)
	}
	want := []readied{{Number: 1, At: at("2026-12-01T10:00:00Z"), Undone: true}, {Number: 2, At: at("2026-12-01T10:00:00Z")}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Given rows, when written, then each is one line under the header, with
// no rate, target nor threshold.
func TestWriteRows(t *testing.T) {
	var b bytes.Buffer
	_ = writeRows(&b, "week", []row{{Role: "developer", From: since, Judged: 18, SentBack: 9}})
	want := "week        role       judged  sent back  accepted\n2026-11-30  developer  18      9          9\n"
	if b.String() != want {
		t.Errorf("got\n%q\nwant\n%q", b.String(), want)
	}
}
