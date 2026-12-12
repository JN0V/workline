package backlog

import (
	"fmt"
	"slices"
	"time"

	"github.com/JN0V/workline/internal/line/issue/record"
)

// SymptomSince is s, said not green when it was written before after,
// RFC 3339 ("" for any): the tester's run that the line started then
// failed, and left an older proof in its place.
func SymptomSince(s record.Symptom, after string) record.Symptom {
	from, err := time.Parse(time.RFC3339, after)
	if after == "" || err != nil {
		return s
	}
	if ran, err := time.Parse(time.RFC3339, s.Ran); err != nil || ran.Before(from) {
		s.Green = false
		s.Why = "the tester's proof on it is older than its run now, which wrote none: not read as proof"
	}
	return s
}

// proves says why s does not prove the symptom of a parent whose parts
// are parts, "" when it does: green, run once all of them were closed.
func proves(s record.Symptom, parts []int) string {
	if !s.Green {
		return s.Why
	}
	var late []int
	for _, n := range parts {
		if !slices.Contains(s.Parts, n) {
			late = append(late, n)
		}
	}
	if len(late) > 0 {
		return fmt.Sprintf("its reproduction test ran before %s closed: not on the code that closed it", record.IssueList(late))
	}
	return ""
}
