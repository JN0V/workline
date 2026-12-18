package auditor

import (
	"fmt"
	"testing"
)

// One in ten per role and kind, at least one when a kind has any: a rare
// kind is drawn beside a common one, and the same on a rerun.
func TestDrawEach(t *testing.T) {
	var acts []Act
	for i := range 23 {
		acts = append(acts, Act{Role: reviewRole, Kind: "dropped", Ref: fmt.Sprintf("#%d", i), key: fmt.Sprintf("d%d", i)})
	}
	acts = append(acts, Act{Role: reviewRole, Kind: "kept", Ref: "#1", key: "k1"}, Act{Role: productOwner, Kind: "ready", Ref: "#9", key: "r9"})
	drawn, counts := drawEach("2026-W41", acts)
	want := "[{product-owner ready 1 1} {reviewer dropped 23 3} {reviewer kept 1 1}]"
	if fmt.Sprint(counts) != want {
		t.Errorf("counts: %v, want %s", counts, want)
	}
	if len(drawn) != 5 || drawn[0].Role != productOwner || drawn[0].Verdict != "not-read" {
		t.Errorf("drawn: %+v", drawn)
	}
	again, _ := drawEach("2026-W41", append([]Act(nil), acts...))
	if fmt.Sprint(drawn) != fmt.Sprint(again) {
		t.Errorf("a rerun drew %v, then %v", drawn, again)
	}
}
