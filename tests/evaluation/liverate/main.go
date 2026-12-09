// Liverate prints, per role and per week or day, the items a person
// judged, sent back and accepted, then the line's facts (Part of, blocks
// after a person's answer, objection answers that landed), read from the
// forge: the live half of a role's
// "8 of 10" (docs/spec/conformance/live-rate.md). Raw counts, no
// target, no threshold; what a count means for a role is judged
// elsewhere. rate.go says what each role's items are.
//
//	go run ./tests/evaluation/liverate -repo JN0V/workline -since 2026-11-23 -by day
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
	blocked := flag.String("blocked", "workline:blocked", "the label the line blocks an issue with")
	by := flag.String("by", "week", "the period counted: week or day")
	flag.Parse()
	if *repo == "" {
		fmt.Fprintln(os.Stderr, "liverate: -repo owner/name is needed")
		os.Exit(2)
	}
	period := map[string]func(time.Time) time.Time{"week": monday, "day": dayOf}[*by]
	if period == nil {
		fmt.Fprintln(os.Stderr, "liverate: -by is week or day")
		os.Exit(2)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	since, err := day(*sinceFlag, today.AddDate(0, 0, -28))
	if err == nil {
		var until time.Time
		if until, err = day(*untilFlag, today.AddDate(0, 0, 1)); err == nil {
			err = run(os.Stdout, *repo, since, until, flags{*ready, *verdict, *blocked, *by}, period)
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

// flags are the project's names, and the period's.
type flags struct{ ready, verdict, blocked, by string }

func run(w io.Writer, repo string, since, until time.Time, f flags, by func(time.Time) time.Time) error {
	changes, err := githubChanges(repo, since, f.verdict)
	if err != nil {
		return err
	}
	readies, err := githubReadies(repo, since, f.ready)
	if err != nil {
		return err
	}
	open, err := githubOpened(repo, since)
	if err != nil {
		return err
	}
	blocks, err := githubBlocks(repo, since, f.blocked)
	if err != nil {
		return err
	}
	answers, err := githubAnswers(repo, since)
	if err != nil {
		return err
	}
	if err := writeRows(w, f.by, tally(changes, readies, since, until, by)); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w)
	return writeLine(w, f.by, lineTally(open, blocks, answers, since, until, by))
}

// writeRows writes the rows as a table: period, role, judged, sent back,
// accepted.
func writeRows(w io.Writer, period string, rows []row) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "%s\trole\tjudged\tsent back\taccepted\n", period)
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\n", r.From.Format(time.DateOnly), r.Role, r.Judged, r.SentBack, r.Accepted())
	}
	return tw.Flush() // the writes' errors come back here
}

// writeLine writes the line's facts as a table, one period a line.
func writeLine(w io.Writer, period string, rows []lineRow) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "%s\tdeveloper opened\tPart of\tblocks\tafter a person's answer\tobjection answers\tlanded\n", period)
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\n", r.From.Format(time.DateOnly), r.Opened, r.PartOf, r.Blocks, r.Again, r.Answers, r.Landed)
	}
	return tw.Flush()
}
