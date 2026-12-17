package states

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// answers is decide's forge given as values: what each ask answers, and
// the asks made, in order, to show which branch asked what.
type answers struct {
	asked  []string
	freeOf string              // freed's reason; "" when not free
	mr     *forge.MergeRequest // round's pull request
	full   string              // room's reason to wait
	fail   error               // room's error
}

func (a *answers) timedOut(Record) (key, said, waits string, err error) {
	a.asked = append(a.asked, "timedOut")
	return "", "", "", nil
}

func (a *answers) freed(rec Record) (Record, string, error) {
	a.asked = append(a.asked, "freed")
	return rec, a.freeOf, nil
}

func (a *answers) parent(*Result) (*stateStep, error) {
	a.asked = append(a.asked, "parent")
	return nil, nil
}

func (a *answers) round() (*forge.MergeRequest, error) {
	a.asked = append(a.asked, "round")
	return a.mr, nil
}

func (a *answers) room(time.Time) (why, passed string, err error) {
	a.asked = append(a.asked, "room")
	return a.full, "", a.fail
}

func (a *answers) woken(now Record) (Record, error) {
	a.asked = append(a.asked, "woken")
	return now, nil
}

var decideAt = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

// decideLine is a line of four states: refine (the product owner), tests
// (the tester), ready (the developer), doing.
func decideLine() *routing.Config {
	return &routing.Config{States: []routing.State{
		{Name: refineState, Label: "workline:refine", Role: record.Keeper, Next: "tests"},
		{Name: "tests", Label: "workline:tests", Role: testerRole, Next: "ready"},
		{Name: "ready", Label: "workline:ready", Role: developerRole, Next: "doing"},
		{Name: "doing", Label: "workline:doing", Role: developerRole},
	}}
}

// factsIn are the facts of issue 7 in state name of decideLine, no record
// yet, a.
func factsIn(t *testing.T, name string, a *answers) stepFacts {
	t.Helper()
	cfg := decideLine()
	s, ok := cfg.State(name)
	if !ok {
		t.Fatalf("no state %s", name)
	}
	return stepFacts{cfg: cfg, is: forge.Issue{ID: 7, Body: "## Need\n\nA need.", Labels: []string{s.Label}},
		s: s, name: s.Role, trail: forge.Trail{Labeled: "2026-12-10T09:00:00Z"}, at: decideAt, later: a}
}

// ranOn makes f's record the one of a step run on its input as it is:
// not due again on it.
func ranOn(f *stepFacts) {
	f.had = true
	f.rec = Record{State: f.s.Name, Body: bodyHash(f.is.Body), Labeled: f.trail.Labeled, Hops: 1, Reached: f.s.Name,
		Labels: inputLabels(f.is.Labels)}
}

func rulesOf(res *Result) []string {
	var rules []string
	for _, f := range res.Findings {
		rules = append(rules, f.Rule)
	}
	return rules
}

func TestDecideWakesItsRoleAtTheFactsMoment(t *testing.T) {
	a := &answers{}
	res := &Result{}
	st, w, err := decide(res, factsIn(t, "ready", a))
	if err != nil || w != nil || st == nil {
		t.Fatalf("decide = %v, %v, %v; want a step", st, w, err)
	}
	if st.role != developerRole || st.write.Record.Ran != decideAt.Format(time.RFC3339) || st.write.Record.Hops != 1 {
		t.Errorf("step = %s, ran %s, hops %d; want the developer, ran at the facts' moment, one hop", st.role, st.write.Record.Ran, st.write.Record.Hops)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-wakes"}) || res.Findings[0].Message != "its state, ready, wakes the developer" {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"round", "room", "woken"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v: nothing more of the forge", a.asked, want)
	}
}

func TestDecideRoundResumesNoClaim(t *testing.T) {
	a := &answers{mr: &forge.MergeRequest{ID: 42}}
	res := &Result{}
	st, w, err := decide(res, factsIn(t, "ready", a))
	if err != nil || w != nil || st != nil {
		t.Fatalf("decide = %v, %v, %v; want nothing to run nor write", st, w, err)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-round"}) ||
		res.Findings[0].Message != "its step is the developer's review round on its pull request 42, not a new claim" {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"round"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v: no room asked once the round is found", a.asked, want)
	}
}

func TestDecideHopsCappedBlocks(t *testing.T) {
	a := &answers{}
	f := factsIn(t, "ready", a)
	f.cfg.MaxHops = 3
	f.had = true
	f.rec = Record{State: "doing", Body: bodyHash(f.is.Body), Hops: 3, Reached: "doing"}
	res := &Result{}
	st, w, err := decide(res, f)
	if err != nil || st != nil || w == nil {
		t.Fatalf("decide = %v, %v, %v; want the issue blocked", st, w, err)
	}
	want := "4 state steps on this issue, past max-hops (3): roles sent it back and forth; its state was ready; no role weighs it here, the project not routing the product-owner on issue"
	if w.Blocked != want || w.Record.State != BlockedState || w.Record.From != "ready" || w.Record.Since != decideAt.Format(time.RFC3339) {
		t.Errorf("write = %+v", w)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"hops-capped"}) || res.Findings[0].Message != want+": moved to "+BlockedState {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"round"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v", a.asked, want)
	}
}

// A guard wakes a judgement: Given an issue past max-hops, the product
// owner routed on issue, When decide reads it, Then its step runs, the
// product owner told the guard first, and the record keeps the hop it
// is judged at; nothing blocked.
func TestDecideHopsCappedJudged(t *testing.T) {
	a := &answers{}
	f := factsIn(t, "ready", a)
	f.cfg.MaxHops = 3
	f.cfg.Events = map[string][]string{IssueEvent: {record.Keeper, developerRole}}
	f.had = true
	f.rec = Record{State: "doing", Body: bodyHash(f.is.Body), Hops: 3, Reached: "doing"}
	res := &Result{}
	st, w, err := decide(res, f)
	if err != nil || st == nil || w != nil {
		t.Fatalf("decide = %v, %v, %v; want its step, judged first", st, w, err)
	}
	want := "4 state steps on this issue, past max-hops (3): roles sent it back and forth; its state was ready"
	if st.judge != want || st.write.Record.Judged != 4 || st.write.Record.Hops != 4 || st.write.Record.State != "ready" {
		t.Errorf("step = %+v", st)
	}
	if got := rulesOf(res); len(got) == 0 || got[0] != "hops-capped" || !strings.HasPrefix(res.Findings[0].Message, want+": the product owner weighs it") {
		t.Errorf("findings = %v", res.Findings)
	}
}

// The number stays: Given an issue judged at its fourth hop, max-hops 3,
// When its seventh step is due, Then no guard is said; at its eighth,
// past 3 since its judgement, it is said again.
func TestDecideHopsJudgedCountsOn(t *testing.T) {
	for hops, capped := range map[int]bool{6: false, 7: true} {
		a := &answers{}
		f := factsIn(t, "ready", a)
		f.cfg.MaxHops = 3
		f.cfg.Events = map[string][]string{IssueEvent: {record.Keeper, developerRole}}
		f.had = true
		f.rec = Record{State: "doing", Body: bodyHash(f.is.Body), Hops: hops, Judged: 4, Reached: "doing"}
		res := &Result{}
		st, _, err := decide(res, f)
		if err != nil || st == nil {
			t.Fatalf("hops %d: decide = %v, %v", hops, st, err)
		}
		if (st.judge != "") != capped || slices.Contains(rulesOf(res), "hops-capped") != capped {
			t.Errorf("hops %d: judge %q, findings %v; want capped %v", hops+1, st.judge, res.Findings, capped)
		}
	}
}

// A judgement announced is asked: Given a bug past max-hops whose size
// the product owner predicted past its normal, its tests written, When
// decide blocks it on its size, Then no guard is said nor kept judged:
// it comes at the next step.
func TestDecideHopsSplitFirstJudgesNothing(t *testing.T) {
	a := &answers{}
	f := factsIn(t, "ready", a)
	f.cfg.MaxHops = 3
	f.cfg.Events = map[string][]string{IssueEvent: {record.Keeper, developerRole}}
	days := 7
	f.cfg.Revisit = &days
	f.is.Labels = append(f.is.Labels, "bug")
	f.comments = []string{record.FormatState(record.State{Confirmed: "d8c4dff", SplitTests: true}) + "\n" + record.StateMarker(record.Keeper)}
	f.had = true
	f.rec = Record{State: "doing", Body: bodyHash(f.is.Body), Hops: 3, Reached: "doing"}
	res := &Result{}
	st, w, err := decide(res, f)
	if err != nil || st != nil || w == nil || w.Record.SizeOf != inputname.SizePredicted {
		t.Fatalf("decide = %v, %+v, %v; want it blocked on its size", st, w, err)
	}
	if w.Record.Judged != 0 || slices.Contains(rulesOf(res), "hops-capped") {
		t.Errorf("judged %d, findings %v; want no guard said nor kept", w.Record.Judged, res.Findings)
	}
}

func TestDecideActedAsksFreedOnly(t *testing.T) {
	a := &answers{}
	f := factsIn(t, "ready", a)
	ranOn(&f)
	res := &Result{}
	st, w, err := decide(res, f)
	if err != nil || st != nil || w != nil {
		t.Fatalf("decide = %v, %v, %v; want nothing", st, w, err)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-acted"}) ||
		res.Findings[0].Message != "its state, ready, woke the developer already, on the same body and labelling: nothing more to run" {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"freed"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v", a.asked, want)
	}
}

func TestDecideFreedWakesAgain(t *testing.T) {
	a := &answers{freeOf: "#3, held when the line woke the developer on it, is held no more: free to take again"}
	f := factsIn(t, "ready", a)
	ranOn(&f)
	res := &Result{}
	st, _, err := decide(res, f)
	if err != nil || st == nil || st.role != developerRole {
		t.Fatalf("decide = %v, %v; want the developer's step", st, err)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-freed", "state-wakes"}) || res.Findings[0].Message != a.freeOf {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"freed", "round", "room", "woken"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v", a.asked, want)
	}
}

func TestDecideTestsRefusedBlocks(t *testing.T) {
	a := &answers{}
	f := factsIn(t, "tests", a)
	ranOn(&f)
	f.refused = "no scenario names a behaviour"
	res := &Result{}
	st, w, err := decide(res, f)
	if err != nil || st != nil || w == nil {
		t.Fatalf("decide = %v, %v, %v; want the issue blocked", st, w, err)
	}
	want := refusedWhy + "tests: no scenario names a behaviour"
	if w.Blocked != want || w.Record.State != BlockedState {
		t.Errorf("write = %+v", w)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"tests-refused"}) {
		t.Errorf("findings = %v", res.Findings)
	}
	if len(a.asked) != 0 {
		t.Errorf("asked %v, want nothing of the forge", a.asked)
	}
}

// lastRunOn is f's issue moved back to refine from a block in refine,
// the product owner's last run there on the same input, said.
func lastRunOn(t *testing.T, a *answers, said string, times int) stepFacts {
	t.Helper()
	f := factsIn(t, refineState, a)
	f.had = true
	f.rec = Record{State: BlockedState, From: refineState, Body: bodyHash(f.is.Body), Hops: 1, Reached: refineState,
		Labels: "x", Last: map[string]LastRun{record.Keeper: {State: refineState, Body: bodyHash(f.is.Body),
			Labels: inputLabels(f.is.Labels), Given: givenNow(nil), Talk: talkHash(nil), Said: said, Times: times}}}
	return f
}

func TestDecideSameInputBlocks(t *testing.T) {
	a := &answers{}
	res := &Result{}
	st, w, err := decide(res, lastRunOn(t, a, "", 0))
	if err != nil || st != nil || w == nil {
		t.Fatalf("decide = %v, %v, %v; want the issue blocked", st, w, err)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-same-input"}) ||
		!strings.HasPrefix(w.Blocked, "the product owner read it in refine before it was blocked, on this same text") {
		t.Errorf("findings = %v, blocked %q", res.Findings, w.Blocked)
	}
	if len(a.asked) != 0 {
		t.Errorf("asked %v, want nothing of the forge", a.asked)
	}
}

func TestDecideGivenWhatItSaidItLacked(t *testing.T) {
	a := &answers{}
	res := &Result{}
	st, w, err := decide(res, lastRunOn(t, a, "internal/x.go", 1))
	if err != nil || w != nil || st == nil {
		t.Fatalf("decide = %v, %v, %v; want a step", st, w, err)
	}
	if st.inputs[inputname.NeedsInput] != "internal/x.go" {
		t.Errorf("inputs = %v, want the code it named", st.inputs)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-given", "state-wakes"}) ||
		res.Findings[0].Message != "the product-owner said it lacks code on this same input: run again, given internal/x.go" {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"round", "room", "woken"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v: no delay asked of a step due", a.asked, want)
	}
}

func TestDecideNeedsSpentBlocks(t *testing.T) {
	a := &answers{}
	res := &Result{}
	st, w, err := decide(res, lastRunOn(t, a, "internal/x.go", 2))
	if err != nil || st != nil || w == nil {
		t.Fatalf("decide = %v, %v, %v; want the issue blocked", st, w, err)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"needs-spent"}) || w.Record.Since != decideAt.Format(time.RFC3339) {
		t.Errorf("findings = %v, since %s", res.Findings, w.Record.Since)
	}
}

// TestDecideUnreadBodyAgainAfterTheBackoff: refine's last run left no
// state of the product owner's on this body. Within the error backoff
// of the facts' moment it waits, the heartbeat on; past it, woken again.
// The backoff is judged against f.at, never the wall clock.
func TestDecideUnreadBodyAgainAfterTheBackoff(t *testing.T) {
	for _, c := range []struct {
		ago   time.Duration
		rules []string
		asked []string
		step  bool
	}{
		{5 * time.Minute, []string{"state-acted"}, []string{"timedOut", "parent"}, false},
		{20 * time.Minute, []string{"state-unread-body", "state-wakes"}, []string{"timedOut", "round", "room", "woken"}, true},
	} {
		a := &answers{}
		f := factsIn(t, refineState, a)
		ranOn(&f)
		f.rec.Ran = decideAt.Add(-c.ago).Format(time.RFC3339)
		res := &Result{}
		st, w, err := decide(res, f)
		if err != nil || w != nil || (st != nil) != c.step {
			t.Fatalf("%s ago: decide = %v, %v, %v", c.ago, st, w, err)
		}
		if got := rulesOf(res); !slices.Equal(got, c.rules) {
			t.Errorf("%s ago: findings = %v, want %v", c.ago, res.Findings, c.rules)
		}
		if waiting := slices.Equal(res.Waiting, []int{7}); waiting == c.step {
			t.Errorf("%s ago: waiting = %v", c.ago, res.Waiting)
		}
		if !slices.Equal(a.asked, c.asked) {
			t.Errorf("%s ago: asked %v, want %v", c.ago, a.asked, c.asked)
		}
	}
}

func TestDecideWaitsForRoom(t *testing.T) {
	a := &answers{full: "doing holds 2 issues, its limit"}
	res := &Result{}
	st, w, err := decide(res, factsIn(t, "ready", a))
	if err != nil || st != nil || w == nil {
		t.Fatalf("decide = %v, %v, %v; want the wait written", st, w, err)
	}
	if w.Waits != a.full || w.Record.Waits != "doing" {
		t.Errorf("write = %+v, want it waiting on doing", w)
	}
	if got := rulesOf(res); !slices.Equal(got, []string{"state-waits"}) ||
		res.Findings[0].Message != "its state, ready, waits to wake the developer: "+a.full {
		t.Errorf("findings = %v", res.Findings)
	}
	if want := []string{"round", "room"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v: not woken while it waits", a.asked, want)
	}
}

func TestDecideReturnsAnAsksError(t *testing.T) {
	a := &answers{fail: errors.New("the forge is down")}
	res := &Result{}
	st, w, err := decide(res, factsIn(t, "ready", a))
	if !errors.Is(err, a.fail) || st != nil || w != nil {
		t.Fatalf("decide = %v, %v, %v; want the ask's error alone", st, w, err)
	}
	if len(res.Findings) != 0 {
		t.Errorf("findings = %v, want none said", res.Findings)
	}
	if want := []string{"round", "room"}; !slices.Equal(a.asked, want) {
		t.Errorf("asked %v, want %v: nothing asked after the error", a.asked, want)
	}
}
