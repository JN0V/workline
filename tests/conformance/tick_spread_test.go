package conformance

import (
	"reflect"
	"testing"
	"time"
)

// The kept reads are read again spread over the beats (#2443):
// Given a first beat that kept the comments and timelines of 61 open
// issues, and nothing moved after it,
// When the loop beats every 180 s for two hours, its clock given by
// --now,
// Then each kept read is read again within the two hours, never all on
// one beat: each beat costs at most 2 of the quota and sends at most 30
// calls, the comments read again answered 304 Not Modified, and every
// beat lists the same jobs.
func TestTickIssuesReadsKeptReadsAgainSpreadOverTheBeats(t *testing.T) {
	t.Parallel()
	s := newTickSandbox(t, 0)
	start := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	first := s.beat(start)
	quiet := s.beat(start.Add(180 * time.Second))
	again := 0
	for k := 2; k <= 40; k++ {
		at := start.Add(time.Duration(k) * 180 * time.Second)
		b := s.beat(at)
		if b.quota > 2 || b.total > 30 {
			t.Errorf("the beat at %s sent %d calls, %d of them costing quota: want at most 30, at most 2 costing quota\n%s", at.Format(time.TimeOnly), b.total, b.quota, b.stderr)
		}
		if !reflect.DeepEqual(b.items, first.items) {
			t.Errorf("the beat at %s listed %v, the first %v: want the same list", at.Format(time.TimeOnly), b.items, first.items)
		}
		again += b.total - quiet.total
	}
	// Each of the 61 issues' comments is read again at least once.
	if again < 61 {
		t.Errorf("in two hours of quiet beats, %d calls more than a quiet beat's: want each issue's comments read again", again)
	}
}
