package engine

import (
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
)

// A tally within two forge runs' times is neither's for sure: both runs'
// tokens are not known, never a guess.
func TestRunTokensSharedTallyNotKnown(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	runs := []forge.Run{
		{Name: "a", Started: at(-time.Hour), Updated: at(-30 * time.Minute)},
		{Name: "b", Started: at(-50 * time.Minute), Updated: at(-40 * time.Minute)},
		{Name: "c", Started: at(-20 * time.Minute), Updated: at(-10 * time.Minute)},
	}
	id := func(d time.Duration) string { return now.Add(d).Format("20060102T150405.000000000") + "-reviewer" }
	tallies := []RunTally{
		{Run: id(-45 * time.Minute), Calls: 1, Fresh: 1000},
		{Run: id(-15 * time.Minute), Calls: 2, Fresh: 2500},
	}
	got := runTokens(runs, tallies, now)
	if got[0] != -1 || got[1] != -1 || got[2] != 2500 {
		t.Errorf("runTokens = %v, want [-1 -1 2500]", got)
	}
	for n, want := range map[int]string{-1: "tokens not known", 0: "0 tokens", 999: "999 tokens", 1000: "1,000 tokens", 1234567: "1,234,567 tokens"} {
		if s := tokensSaid(n); s != want {
			t.Errorf("tokensSaid(%d) = %q, want %q", n, s, want)
		}
	}
}
