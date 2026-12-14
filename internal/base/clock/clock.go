// Package clock is the one seam through which the line reads the time
// (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, step 1): the line, the product owner and the backlog read
// Now, never time.Now, so the line simulator runs them on its own clock.
package clock

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// warn and fixed say once that the clock is not the machine's.
var warn, fixed sync.Once

// Fixed names the variable that fixes the time, RFC 3339: the line
// simulator's clock, which the role scripts the engine runs inherit.
// Unset, the machine's clock; set, said once on stderr; not a time, the
// machine's clock too, said once.
const Fixed = "WORKLINE_CLOCK"

// Now is the time; a test sets its own.
var Now = func() time.Time {
	if v := os.Getenv(Fixed); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err == nil {
			fixed.Do(func() { fmt.Fprintf(os.Stderr, "workline: the clock is fixed at %s (%s)\n", v, Fixed) })
			return t
		}
		warn.Do(func() {
			fmt.Fprintf(os.Stderr, "workline: %s=%q is not an RFC 3339 time: the machine's clock is read\n", Fixed, v)
		})
	}
	return time.Now()
}

// FixedAt is the time Fixed sets, and true; false when the clock is the
// machine's: unset, or not a time.
func FixedAt() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, os.Getenv(Fixed))
	return t, err == nil
}

// Since is the time elapsed since t, on Now.
func Since(t time.Time) time.Duration { return Now().Sub(t) }
