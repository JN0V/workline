package record

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// Day reads a forge's time — RFC 3339 or YYYY-MM-DD — as its day in UTC;
// "" when it does not read.
func Day(s string) string {
	if t, ok := ReadMoment(s); ok {
		return t.UTC().Format(DateLayout)
	}
	return ""
}

// Moment reads a forge's time, RFC 3339 or YYYY-MM-DD; false when it is
// neither.
func Moment(s string) (time.Time, bool) { return ReadMoment(s) }

// ReadMoment reads a forge's time, RFC 3339 or YYYY-MM-DD.
func ReadMoment(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(DateLayout, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// Offered says whether an issue may be offered to whoever builds next:
// ready, not blocked (ADR-0059), waiting on no open issue, no parent
// (ADR-0028, ADR-0029).
func Offered(is forge.Issue, open map[int]bool) bool {
	return slices.Contains(is.Labels, LabelReady) && !slices.Contains(is.Labels, LabelBlocked) && !Parked(is) && len(Waiting(is, open)) == 0 && len(Parts(is)) == 0
}

// Plural says a count of a thing: "1 day", "14 days".
func Plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
