package tick

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// urgent adds an Urgent issue #41 with no state, labelled at the given
// time, to the fake forge o reads.
func urgent(t *testing.T, o Options, labelled string) {
	t.Helper()
	path := o.Forge.(*forge.Fake).Path
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s.Issues = append(s.Issues, forge.FakeItem{ID: 41, Title: "urgent", Labels: []string{"workline:priority/1"},
		LabelEvents: []forge.LabelEvent{{Label: "workline:priority/1", Added: true, Author: "ann", Created: labelled}}})
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A backlog run that failed is tried again once, an hour after its end
// Given a `workline gardening backlog` run that failed, and a backlog due
// but for it (Ready below its target, or an Urgent issue pending),
// When the tick runs, at 02:20,
// Then it is listed 60 minutes after that run's end, not before; when the
// backlog run before it failed too, not until that one is 24 hours old;
// while it is held, the beat says the run failed and when it is tried
// again. Runs are given newest first.
func TestDueFailedBacklogRun(t *testing.T) {
	const own, nightly = "workline gardening backlog", "workline gardening nightly"
	past := func(name, started, ended string, success bool) forge.Run {
		return forge.Run{Name: name, Workflow: "workline-gardening.yml", Status: "completed", Started: started, Updated: ended, Success: success}
	}
	for _, c := range []struct {
		name   string
		ready  int
		urgent string // when #41 was labelled Urgent; "" for no such issue
		runs   []forge.Run
		listed bool
		failed string // the failed run's end the beat says; "" for none said
		again  string // when it says it is tried again
	}{
		{"failed 20 minutes ago", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:55:00Z", "2026-11-16T02:00:00Z", false)},
			false, "2026-11-16T02:00:00Z", "2026-11-16T03:00:00Z"},
		{"failed 61 minutes ago", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:14:00Z", "2026-11-16T01:19:00Z", false)},
			true, "", ""},
		{"started 65 minutes ago, failed 59 minutes ago", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:15:00Z", "2026-11-16T01:21:00Z", false)},
			false, "2026-11-16T01:21:00Z", "2026-11-16T02:21:00Z"},
		{"two failures in a row, the last 61 minutes ago", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:14:00Z", "2026-11-16T01:19:00Z", false), past(own, "2026-11-16T00:09:00Z", "2026-11-16T00:14:00Z", false)},
			false, "2026-11-16T01:19:00Z", "2026-11-17T00:09:00Z"},
		{"two failures in a row, the first 24 hours old", 6, "",
			[]forge.Run{past(own, "2026-11-15T03:24:00Z", "2026-11-15T03:29:00Z", false), past(own, "2026-11-15T02:19:00Z", "2026-11-15T02:24:00Z", false)},
			true, "", ""},
		{"an Urgent issue before a run that failed 20 minutes ago, Ready full", 10, "2026-11-16T01:50:00Z",
			[]forge.Run{past(own, "2026-11-16T01:55:00Z", "2026-11-16T02:00:00Z", false)},
			false, "2026-11-16T02:00:00Z", "2026-11-16T03:00:00Z"},
		{"the same, failed 61 minutes ago", 10, "2026-11-16T01:10:00Z",
			[]forge.Run{past(own, "2026-11-16T01:14:00Z", "2026-11-16T01:19:00Z", false)},
			true, "", ""},
		{"the same, a success before the Urgent label", 10, "2026-11-16T01:10:00Z",
			[]forge.Run{past(own, "2026-11-16T01:14:00Z", "2026-11-16T01:19:00Z", false), past(own, "2026-11-16T00:09:00Z", "2026-11-16T00:14:00Z", true)},
			true, "", ""},
		{"an Urgent issue after the failed run started", 10, "2026-11-16T02:05:00Z",
			[]forge.Run{past(own, "2026-11-16T01:55:00Z", "2026-11-16T02:00:00Z", false)},
			true, "", ""},
		{"a success after a failure", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:14:00Z", "2026-11-16T01:19:00Z", true), past(own, "2026-11-16T00:09:00Z", "2026-11-16T00:14:00Z", false)},
			false, "", ""},
		{"a nightly that succeeded between two failures", 6, "",
			[]forge.Run{past(own, "2026-11-16T01:55:00Z", "2026-11-16T02:00:00Z", false), past(nightly, "2026-11-16T01:00:00Z", "2026-11-16T01:05:00Z", true),
				past(own, "2026-11-16T00:09:00Z", "2026-11-16T00:14:00Z", false)},
			false, "", ""},
		{"failed 20 minutes ago, nothing due without it", 10, "",
			[]forge.Run{past(own, "2026-11-16T01:55:00Z", "2026-11-16T02:00:00Z", false)},
			false, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := setUp(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n",
				c.ready, append(slices.Clone(c.runs), done...), "")
			if c.urgent != "" {
				urgent(t, o, c.urgent)
			}
			r := Due(o)
			if got := slices.Contains(jobsOf(r), "backlog"); got != c.listed {
				t.Errorf("backlog listed %v, want %v; said %v", got, c.listed, r.Said)
			}
			i := slices.IndexFunc(r.Said, func(s string) bool { return strings.HasPrefix(s, "backlog: ") && strings.Contains(s, "failed") })
			switch {
			case c.failed == "" && i >= 0:
				t.Errorf("said %q, want no failed run holding the backlog", r.Said[i])
			case c.failed != "" && (i < 0 || !strings.Contains(r.Said[i], c.failed) || !strings.Contains(r.Said[i], c.again)):
				t.Errorf("said %q, want the run that failed at %s, tried again at %s", r.Said, c.failed, c.again)
			}
		})
	}
}

// A backlog run that fails each time costs two runs in 24 hours
// Given Ready below its target for two days, and each backlog run failing
// 3 minutes after its start,
// When the tick runs every 3 minutes,
// Then four runs start in the two days, not one at each beat.
func TestDueLastingBacklogFailure(t *testing.T) {
	o := setUp(t, "routing: {events: {schedule: [product-owner], issue: [tester, developer]}, wip: {ready: 10}}\n", 6, nil, "")
	path := o.Forge.(*forge.Fake).Path
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	var starts []string
	for at := now; at.Before(now.Add(48 * time.Hour)); at = at.Add(3 * time.Minute) {
		o.Now = at
		if !slices.Contains(jobsOf(Due(o)), "backlog") {
			continue
		}
		starts = append(starts, at.Sub(now).String())
		s.Runs = append([]forge.Run{{Name: "workline gardening backlog", Workflow: "workline-gardening.yml", Status: "completed",
			Started: at.Format(time.RFC3339), Updated: at.Add(3 * time.Minute).Format(time.RFC3339)}}, s.Runs...)
		if data, err = json.Marshal(s); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(starts) != 4 {
		t.Errorf("%d backlog runs started, at %v; want 4, two in each 24 hours", len(starts), starts)
	}
	t.Log(starts)
}
