package states

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// A role's move out of Blocked keeps the hop count; a person's starts it
// again (#2609).
func TestDueHopsOutOfBlocked(t *testing.T) {
	blocked := Record{State: BlockedState, Body: "x", Hops: 3, From: "ready", Since: "2026-11-04T08:00:00Z"}
	for _, c := range []struct {
		name      string
		revisited string
		labeled   string
		hops      int
	}{
		{"role's move, just after its read", "2026-11-12T08:00:00Z", "2026-11-12T08:00:20Z", 4},
		{"role's move, at the window's end", "2026-11-12T08:00:00Z", "2026-11-12T09:00:00Z", 4},
		{"person's move, never read again", "", "2026-11-12T08:00:20Z", 1},
		{"person's move, days after the read", "2026-11-05T08:00:00Z", "2026-11-10T10:00:00Z", 1},
		{"person's move, past the window", "2026-11-12T08:00:00Z", "2026-11-12T09:00:01Z", 1},
		{"label before the read: a person's", "2026-11-12T08:00:00Z", "2026-11-12T07:59:00Z", 1},
		{"label undated: a person's", "2026-11-12T08:00:00Z", "", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := blocked
			rec.Revisited = c.revisited
			now, ok := due(nil, routing.State{Name: "ready"}, forge.Issue{Body: "b"}, c.labeled, "", rec, true)
			if !ok || now.Hops != c.hops {
				t.Fatalf("due: ok %v, hops %d; want %d", ok, now.Hops, c.hops)
			}
		})
	}
}
