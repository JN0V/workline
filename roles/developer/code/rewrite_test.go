package developer

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// A test dropped is taken out only on the issue's Draft's record read,
// that record no longer naming it (#2638).
func TestTakeRewritesDropsOnARecordReadOnly(t *testing.T) {
	asked := []devmark.Asked{{Key: "tester|tests/a.sh|dropped", Where: "tests/a.sh", Holds: testerHolds}}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/b.sh": "b1"}}); len(kept) != 1 || taken["tests/a.sh"] != "" || len(taken) != 1 {
		t.Errorf("a test the record dropped: kept %v, taken %v", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("no Draft read: kept %v, taken %v, want none", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/a.sh": "a1"}}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("a test the record still names: kept %v, taken %v, want none", kept, taken)
	}
}

func TestTakenAcceptanceFollowsTheDraft(t *testing.T) {
	got := takenAcceptance([]string{"tests/old.sh", "tests/zero.sh"}, map[string]string{"tests/old.sh": "", "tests/new.sh": "n1"})
	if want := []string{"tests/new.sh", "tests/zero.sh"}; !slices.Equal(got, want) {
		t.Errorf("takenAcceptance = %v, want %v", got, want)
	}
}
