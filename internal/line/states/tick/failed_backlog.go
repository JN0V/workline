package tick

import (
	"fmt"
	"slices"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// backlogRetry: how long after its end a failed backlog run is the last
// one; then one is tried again, once.
const backlogRetry = 60 * time.Minute

// failedBacklog is a failed backlog run that counts as the last one:
// what BacklogDue would read without it, and what the beat says when it
// holds a run back.
type failedBacklog struct{ without, said string }

// lastBacklog is the last backlog run of runs, newest first, started at
// from or after, as states.BacklogDue reads it: a run that succeeded under one
// of j's names, or one that failed under its key. A failed one counts for
// backlogRetry after its end or, when the one before it failed too, until
// that one is past backlogLookBack: a run failing each time is started
// twice a day, not at each beat. Failed is that run, nil when none counts.
func lastBacklog(runs []forge.Run, j job, from, now time.Time) (last string, failed *failedBacklog) {
	runs = slices.DeleteFunc(slices.Clone(runs), func(r forge.Run) bool { return !r.Success && r.Name != j.key })
	run, ok := lastOf(runs, j.names(), from)
	if !ok {
		return "none", nil
	}
	if run.Success {
		return span(run), nil
	}
	without := "none"
	if good, ok := lastOf(slices.DeleteFunc(slices.Clone(runs), func(r forge.Run) bool { return !r.Success }), j.names(), from); ok {
		without = span(good)
	}
	end, _ := time.Parse(time.RFC3339, ended(run))
	again, twice := end.Add(backlogRetry), ""
	before := runs[slices.Index(runs, run)+1:]
	if b, ok := lastOf(before, j.names(), from); ok && !b.Success {
		twice = ", as the one before it"
		if start, err := time.Parse(time.RFC3339, b.Started); err == nil && start.Add(backlogLookBack).After(again) {
			again = start.Add(backlogLookBack)
		}
	}
	if !now.Before(again) {
		return without, nil
	}
	return span(run), &failedBacklog{without, fmt.Sprintf("backlog: its run %q, ended %s, failed%s: tried again at %s",
		run.Name, ended(run), twice, again.UTC().Format(time.RFC3339))}
}

// ended is when a run ended: its update, its start when none.
func ended(run forge.Run) string {
	if run.Updated == "" {
		return run.Started
	}
	return run.Updated
}

// span is a run as states.BacklogDue reads it.
func span(run forge.Run) string { return run.Started + "/" + ended(run) }
