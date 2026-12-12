package backlog

import (
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/line/issue/record"
)

func TestSuggestFromActs(t *testing.T) {
	for _, c := range []struct {
		level        string
		done, undone int
		want         string
	}{
		{record.Normal, 9, 0, ""},                   // too few
		{record.Normal, 10, 0, record.Enterprising}, // none undone
		{record.Normal, 10, 1, ""},                  // one in ten: not more
		{record.Normal, 10, 2, record.Cautious},     // more than one in ten
		{record.Enterprising, 10, 0, ""},            // already the most
		{record.Enterprising, 20, 3, record.Normal}, // more than one in ten
		{record.Cautious, 30, 0, ""},                // the report's, from the proposals
		{"unknown", 30, 10, ""},                     // a level not read: nothing
	} {
		if got, _ := record.SuggestFromActs(c.level, c.done, c.undone); got != c.want {
			t.Errorf("%s, %d done, %d undone: %q, want %q", c.level, c.done, c.undone, got, c.want)
		}
	}
}

// An act keeps what the run read (ADR-0046): the commit, the issue's body
// by its digest, the agents and models the run asked — none for an act a
// person accepted, theirs.
func TestActRecordsWhatWasRead(t *testing.T) {
	p := &Plan{config: record.Config{Level: record.Normal, Read: record.Read{At: "d8c4dff", Model: "claude:claude-sonnet-5", Bodies: map[int]string{7: "84aa3a3ca6f7"}}}}
	p.recordDid(record.Proposal{Do: "sources", Issue: 7, Sources: []string{"src/a.go"}, Quote: &record.Quote{Issue: 7, Text: "the export"}})
	p.recordDid(record.Proposal{Do: "ready", Issue: 7, Ticked: "@mia"})
	p.recordDid(record.Proposal{Do: "ready", Issue: 9})
	d := p.Record.Did
	if len(d) != 3 {
		t.Fatalf("did: %+v", d)
	}
	if d[0].At != "d8c4dff" || d[0].Model != "claude:claude-sonnet-5" || d[0].Body != "84aa3a3ca6f7" {
		t.Errorf("done alone: %+v", d[0])
	}
	if d[1].Model != "" || d[1].At != "d8c4dff" || d[1].Body != "84aa3a3ca6f7" {
		t.Errorf("accepted by a person: %+v, want no model", d[1])
	}
	if d[2].Body != "" || d[2].At != "d8c4dff" {
		t.Errorf("an issue the run did not read: %+v, want no body", d[2])
	}
}

// Already ready, nothing to say (#2481): a ready recorded again the same
// day, the same, on an issue already ready, adds no new line to the
// record; another reason, another day, or another issue still does.
func TestReadyRecordedAgainKeepsOneDid(t *testing.T) {
	defer func(c func() time.Time) { clock.Now = c }(clock.Now)
	day := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	clock.Now = func() time.Time { return day }
	p := &Plan{config: record.Config{Level: record.Normal}}
	ready := record.Proposal{Do: "ready", Issue: 2353, Why: "its drafts accepted (workline:accepted)", Ticked: "@JN0V"}
	p.recordDid(ready)
	p.recordDid(ready)
	p.recordDid(ready)
	if n := len(p.Record.Did); n != 1 {
		t.Fatalf("ready recorded three times the same day: %d lines, want 1: %+v", n, p.Record.Did)
	}
	p.recordDid(record.Proposal{Do: "ready", Issue: 2353, Why: "the reviewer read its spec"})
	p.recordDid(record.Proposal{Do: "ready", Issue: 9, Why: "its drafts accepted (workline:accepted)", Ticked: "@JN0V"})
	if n := len(p.Record.Did); n != 3 {
		t.Fatalf("another reason, another issue: %d lines, want 3: %+v", n, p.Record.Did)
	}
	day = day.AddDate(0, 0, 1)
	p.recordDid(ready)
	if n := len(p.Record.Did); n != 4 {
		t.Fatalf("the same ready the next day: %d lines, want 4: %+v", n, p.Record.Did)
	}
}
