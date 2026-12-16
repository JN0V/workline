package acts

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// What is next and what is stuck (ADR-0031), said in the job's summary
// (ADR-0038): the
// first ready issues of the order, and each issue waiting on a person past
// a number of days, with since when — rebuilt at every run from the forge,
// nothing of it stored but the day a proposal was first made.

// The defaults and bounds of `next-listed` and `stuck-days`.
const (
	NextListed      = 5
	NextListedLimit = 20
	StuckDays       = 14
	StuckDaysLimit  = 365
)

// What a stuck issue waits on, in the order an issue is said for the
// first: an issue appears once.
const (
	WaitsReady    = "ready"    // ready, nothing started since
	WaitsAsked    = "asked"    // its reporter's answer
	WaitsProposed = "proposed" // a person's answer to a proposal on the issue
	WaitsObsolete = "obsolete" // a second judge, its announcement due
)

var waitsOrder = []string{WaitsReady, WaitsAsked, WaitsProposed, WaitsObsolete}

// Wait is an issue waiting on a person, and since when.
type Wait struct {
	Issue int    `yaml:"issue"`
	Waits string `yaml:"waits"`
	Since string `yaml:"since"`          // the day it started waiting, YYYY-MM-DD
	Act   string `yaml:"act,omitempty"`  // proposed: the kind of act
	Line  string `yaml:"line,omitempty"` // proposed with no issue (an issue to open): its line
}

// Days is how many days lie between a day and now's, in UTC.
func Days(day string, now time.Time) int {
	t, err := time.Parse(record.DateLayout, day)
	if err != nil {
		return 0
	}
	today, _ := time.Parse(record.DateLayout, now.UTC().Format(record.DateLayout))
	return int(today.Sub(t).Hours() / 24)
}

// ReadyWait is a ready issue's wait, from its trail: since the day it last
// got the label, when no pull or merge request nor commit named it since;
// known false when the forge does not say that day.
func ReadyWait(id int, t forge.Trail) (w *Wait, known bool) {
	labeled, ok := record.ReadMoment(t.Labeled)
	if !ok {
		return nil, false
	}
	for _, l := range t.Links {
		if at, ok := record.ReadMoment(l.At); ok && !at.Before(labeled) {
			return nil, true // something started since
		}
	}
	return &Wait{Issue: id, Waits: WaitsReady, Since: record.Day(t.Labeled)}, true
}

// AskedWait is an issue's wait on its reporter: since the last round
// written to them, when no person wrote after it; known false when the
// forge does not say that round's day.
func AskedWait(id int, notes []forge.Note, role string) (w *Wait, known bool) {
	if e := ReadExchange(forge.Bodies(notes), role); e.Rounds == 0 || e.Answered {
		return nil, true
	}
	for i := len(notes) - 1; i >= 0; i-- {
		if record.Round(notes[i].Body, role) {
			if day := record.Day(notes[i].Created); day != "" {
				return &Wait{Issue: id, Waits: WaitsAsked, Since: day}, true
			}
			return nil, false
		}
	}
	return nil, true
}

// ObsoleteWait is an announced issue's wait on a second judge: since the
// day its delay ended, while due and neither closed nor kept.
func ObsoleteWait(id int, o Obsolete) *Wait {
	if o.Announcement == nil || o.Keep != "" || !o.Due || o.From == "" {
		return nil
	}
	return &Wait{Issue: id, Waits: WaitsObsolete, Since: o.From}
}

// Next lists the first n issues of the order bearing workline:ready that
// wait on no open issue and have no parts, the report left out: where to
// start (ADR-0028, ADR-0031).
func Next(open []forge.Issue, report, n int) []forge.Issue {
	var list []forge.Issue
	isOpen := map[int]bool{}
	for _, is := range open {
		if is.ID != report {
			list = append(list, is)
			isOpen[is.ID] = true
		}
	}
	record.Order(list)
	var out []forge.Issue
	for _, is := range list {
		if len(out) >= n {
			break
		}
		if record.Offered(is, isOpen) {
			out = append(out, is)
		}
	}
	return out
}

// Board is what is next and what is stuck, for the job's summary.
type Board struct {
	Next   []forge.Issue
	Stuck  []Wait
	titles map[int]string
	now    time.Time
}

// MakeBoard reads the board from the open issues, the report left out;
// the waits pre found on the forge; the proposals the report holds. An
// issue appears once, in its first list; a wait not past stuck-days, an
// announcement aside, is not stuck.
func MakeBoard(open []forge.Issue, report int, waits []Wait, proposed []record.Pending, cfg record.Config, now time.Time) Board {
	b := Board{titles: map[int]string{}, now: now}
	isOpen := map[int]bool{}
	for _, is := range open {
		b.titles[is.ID], isOpen[is.ID] = is.Title, is.ID != report
	}
	b.Next = Next(open, report, cfg.NextListed)
	seen := map[int]bool{}
	for _, is := range b.Next {
		seen[is.ID] = true
	}
	all := slices.Clone(waits)
	for _, q := range record.ForPerson(proposed) {
		if q.Since != "" && (q.Issue == 0 || isOpen[q.Issue]) {
			w := Wait{Issue: q.Issue, Waits: WaitsProposed, Since: q.Since, Act: q.Act}
			if q.Issue == 0 {
				w.Line = q.Line
			}
			all = append(all, w)
		}
	}
	slices.SortStableFunc(all, func(x, y Wait) int {
		return cmp.Or(cmp.Compare(slices.Index(waitsOrder, x.Waits), slices.Index(waitsOrder, y.Waits)),
			cmp.Compare(x.Since, y.Since), cmp.Compare(x.Issue, y.Issue))
	})
	for _, w := range all {
		switch {
		case w.Issue != 0 && (!isOpen[w.Issue] || seen[w.Issue]):
		case w.Waits != WaitsObsolete && Days(w.Since, now) <= cfg.StuckDays:
		default:
			if w.Issue != 0 {
				seen[w.Issue] = true
			}
			b.Stuck = append(b.Stuck, w)
		}
	}
	return b
}

// StuckLine says what a stuck issue waits on, since when, and what to do,
// as the job's summary says it (ADR-0031; ADR-0038).
func (b Board) StuckLine(w Wait) string {
	since := fmt.Sprintf("%s (%s)", w.Since, record.Plural(Days(w.Since, b.now), "day"))
	switch w.Waits {
	case WaitsReady:
		return fmt.Sprintf("ready since %s; no pull request nor commit names it since: take it, or take `%s` off", since, record.LabelReady)
	case WaitsAsked:
		return fmt.Sprintf("its reporter written to on %s; no answer since", since)
	case WaitsProposed:
		if w.Issue == 0 {
			return fmt.Sprintf("%s — proposed since %s; not answered", strings.TrimSuffix(w.Line, "."), since)
		}
		return fmt.Sprintf("`%s` proposed on it since %s; not answered", w.Act, since)
	case WaitsObsolete:
		return fmt.Sprintf("announced obsolete, its delay past since %s; no second judge closed or kept it: close it, or take `%s` off", since, LabelObsolete)
	}
	return "waits on a person since " + since
}
