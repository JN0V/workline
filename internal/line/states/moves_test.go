package states

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"
	"time"

	wlclock "github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/forge"
)

// moving is a backlog whose every label was put on at one time.
type moving struct {
	drafting
	labeled string
}

func (m *moving) Trail(int, string) (forge.Trail, error) {
	return forge.Trail{Labeled: m.labeled}, nil
}

// fullRecord is a record in state, every other field set to a value of
// its own: what a move keeps is told from what it drops or sets.
func fullRecord(t *testing.T, state string) Record {
	t.Helper()
	var r Record
	v := reflect.ValueOf(&r).Elem()
	for i := range v.NumField() {
		name, n := "old-"+v.Type().Field(i).Name, 100+i
		var old any
		switch v.Field(i).Interface().(type) {
		case string:
			old = name
		case int:
			old = n
		case []int:
			old = []int{n}
		case []string:
			old = []string{name}
		case map[int]string:
			old = map[int]string{n: name}
		case map[string][]int:
			old = map[string][]int{name: {n}}
		case map[string]LastRun:
			old = map[string]LastRun{name: {State: name}}
		case *Errors:
			old = &Errors{Kind: name}
		case *Needs:
			old = &Needs{Said: name}
		case *Weigh:
			old = &Weigh{Key: name}
		default:
			t.Fatalf("Record.%s: give this test a value of its type, %s", v.Type().Field(i).Name, v.Field(i).Type())
		}
		v.Field(i).Set(reflect.ValueOf(old))
	}
	r.State, r.V = state, recordV
	return r
}

// TestMovesOnAFullRecord: the record each of the line's moves writes from
// one with every field set, as JSON: a field kept, dropped or set
// otherwise than before shows here.
func TestMovesOnAFullRecord(t *testing.T) {
	defer func(c func() time.Time) { wlclock.Now = c }(wlclock.Now)
	wlclock.Now = func() time.Time { return time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC) }
	cfg := lineConfig(t, "routing: {events: {issue: [product-owner, tester, developer]}}\n")
	ready, _ := cfg.State("ready")
	tests, _ := cfg.State("tests")
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	const labeled = "2026-09-01T09:00:00Z"
	body := "## Need\n\nx\n\n## Validation\n\n- **One:** Given a, When b, Then c.\n\n## Scope\n\n- `gone.go`\n\nBlocked by #2.\n"
	is := forge.Issue{ID: 3, Body: body, Labels: []string{"workline:size/large"}}
	person := forge.Note{Body: "It fails with LANG=C.", Author: "ann", Insider: true, Created: "2026-10-01T09:00:00Z"}
	on := func(rec Record) *moving {
		return &moving{labeled: labeled, drafting: drafting{counted: counted{
			comments: []string{recordComment(t, rec), person.Body}, open: []forge.Issue{is}, calls: map[string]int{}}}}
	}
	wrote := func(w *StateWrite, err error) Record {
		t.Helper()
		if err != nil || w == nil {
			t.Fatalf("no record written: %v", err)
		}
		return w.Record
	}
	staleOn := func(answer string) Record {
		rec := fullRecord(t, "ready")
		rec.Weigh = &Weigh{Key: "stale:ready:" + labeled, Answer: answer, Why: "gone"}
		_, w, err := stale(&Result{}, cfg, on(rec), newScopeIndex(repo), is, ready)
		return wrote(w, err)
	}
	for _, c := range []struct {
		move string
		got  func() Record
		want string
	}{
		{"due, in another state", func() Record {
			now, _ := due(cfg, ready, is, labeled, "new-Spec", fullRecord(t, "tests"), true)
			return now
		},
			`{"state":"ready","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":104,"judged":104,"reached":"old-Reached","spec":"new-Spec","talk":"old-Talk","closings":{"116":"old-Closings"},"retest":"old-Retest","retest-kept":"old-RetestKept","last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"],"labels":"workline:size/large","parts":"old-Parts","heard":145,"heard-last":"old-HeardLast","answer-held":147}`},
		{"due, in the same state", func() Record {
			now, _ := due(cfg, ready, is, labeled, "new-Spec", fullRecord(t, "ready"), true)
			return now
		},
			`{"state":"ready","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":103,"judged":104,"reached":"old-Reached","spec":"new-Spec","stale":"old-Stale","kept":"old-Kept","talk":"old-Talk","closings":{"116":"old-Closings"},"retest":"old-Retest","retest-kept":"old-RetestKept","person-ready":"old-Person","timeout":"old-Timeout","last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"],"labels":"workline:size/large","parts":"old-Parts","heard":145,"heard-last":"old-HeardLast","answer-held":147}`},
		{"stale, back to refine", func() Record { return staleOn(WeighGo) },
			`{"state":"ready","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":103,"judged":104,"reached":"old-Reached","stale":"ready","talk":"old-Talk","closings":{"116":"old-Closings"},"last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"]}`},
		{"stale, blocked for a person", func() Record { return staleOn(WeighPerson) },
			`{"state":"blocked","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":103,"judged":104,"reached":"old-Reached","from":"ready","why":"in ready since 2026-09-01, past its age of 30 days (routing.stale), and its Scope names ` + "`gone.go`" + `, no longer in the code; the product owner judged a person decides: gone","since":"2026-11-01T09:00:00Z","talk":"old-Talk","closings":{"116":"old-Closings"},"last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"],"weigh":{"key":"stale:ready:2026-09-01T09:00:00Z","asked":"","answer":"person","why":"gone"}}`},
		{"repro, back to refine", func() Record {
			rec := fullRecord(t, "refine")
			_, w, _, err := repro(&Result{}, cfg, on(rec), newTally(), tests, is, rec, true, labeled, []forge.Note{person})
			return wrote(w, err)
		},
			`{"state":"tests","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":103,"judged":104,"reached":"old-Reached","talk":"old-Talk","closings":{"116":"old-Closings"},"last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"]}`},
		{"retest, to its tests", func() Record {
			rec := fullRecord(t, "ready")
			w, _, err := retest(&Result{}, cfg, on(rec), newTally(), ready, is, rec, true, labeled, []string{person.Body})
			return wrote(w, err)
		},
			`{"state":"ready","body":"4be89b94597f","labeled":"2026-09-01T09:00:00Z","hops":103,"judged":104,"reached":"old-Reached","talk":"old-Talk","closings":{"116":"old-Closings"},"retest":"ready","last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"]}`},
		{"revisit, first seen blocked", func() Record {
			open := []forge.Issue{is}
			_, w, err := revisit(&Result{}, cfg, on(fullRecord(t, "ready")), is, &open)
			return wrote(w, err)
		},
			`{"state":"blocked","body":"4be89b94597f","hops":103,"judged":104,"reached":"old-Reached","from":"ready","why":"old-Why","since":"2026-11-01T09:00:00Z","talk":"old-Talk","closings":{"2":""},"last-run":{"old-Last":{"state":"old-Last","body":""}},"spent":{"old-Spent":[136]},"counted":["old-Counted"],"sized":["old-Sized"],"parts":"old-Parts"}`},
	} {
		data, err := json.Marshal(c.got())
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.move, data, c.want)
		}
	}
}

// TestEveryFieldAnswered: every field of Record has an answer in moves for
// each move, and moves names no field that Record has not.
func TestEveryFieldAnswered(t *testing.T) {
	fields := reflect.TypeFor[Record]()
	for i := range fields.NumField() {
		name := fields.Field(i).Name
		for m, a := range moves[name] {
			if a == noAnswer {
				t.Errorf("Record.%s: moves (moves.go) does not say what move %d does with it", name, m)
			}
		}
	}
	for name := range moves {
		if _, ok := fields.FieldByName(name); !ok {
			t.Errorf("moves (moves.go) answers for %s, which is no field of Record", name)
		}
	}
}
