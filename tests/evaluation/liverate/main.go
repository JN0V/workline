// Liverate prints, per role and per week, the items a person judged and
// those they sent back, read from the forge: the live half of a role's
// "8 of 10" (docs/spec/conformance/live-rate.md). Raw counts, no
// target, no threshold; what a count means for a role is judged
// elsewhere. rate.go says what each role's items are.
//
//	go run ./tests/evaluation/liverate -repo JN0V/workline -since 2026-11-23
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"
)

func main() {
	repo := flag.String("repo", "", "the project, owner/name")
	sinceFlag := flag.String("since", "", "the first day counted, YYYY-MM-DD; default: 4 weeks back")
	untilFlag := flag.String("until", "", "the day the count stops, excluded, YYYY-MM-DD; default: tomorrow")
	ready := flag.String("ready", "workline:ready", "the label the line sets an issue ready with")
	verdict := flag.String("verdict", "workline/verdict", "the check the reviewer's verdict is given in")
	flag.Parse()
	if *repo == "" {
		fmt.Fprintln(os.Stderr, "liverate: -repo owner/name is needed")
		os.Exit(2)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	since, err := day(*sinceFlag, today.AddDate(0, 0, -28))
	if err == nil {
		var until time.Time
		if until, err = day(*untilFlag, today.AddDate(0, 0, 1)); err == nil {
			err = run(os.Stdout, *repo, since, until, *ready, *verdict)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "liverate:", err)
		os.Exit(1)
	}
}

// day reads a YYYY-MM-DD flag; empty, the default.
func day(s string, def time.Time) (time.Time, error) {
	if s == "" {
		return def, nil
	}
	return time.Parse(time.DateOnly, s)
}

func run(w io.Writer, repo string, since, until time.Time, ready, verdict string) error {
	changes, err := githubChanges(repo, since, verdict)
	if err != nil {
		return err
	}
	readies, err := githubReadies(repo, since, ready)
	if err != nil {
		return err
	}
	return writeRows(w, weekly(changes, readies, since, until))
}

// writeRows writes the rows as a table: role, week, judged, sent back.
func writeRows(w io.Writer, rows []row) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "week\trole\tjudged\tsent back")
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\n", r.Week.Format(time.DateOnly), r.Role, r.Judged, r.SentBack)
	}
	return tw.Flush() // the writes' errors come back here
}
