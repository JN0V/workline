package landing

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// countsListings is a simulated forge that counts its listings of the
// open merge requests.
type countsListings struct {
	*forge.Fake
	n *int
}

func (c countsListings) ListMergeRequests() ([]forge.MergeRequest, error) {
	*c.n++
	return c.Fake.ListMergeRequests()
}

// The forge refuses to list the merge requests: gardening asks once a
// run, not once a branch; a word due (create) is said not written, with
// the listing's error, each time; a word only taken back is not, none
// being known to be there.
func TestGardeningSaidListsOnceARun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	state := `{"merge-requests-unread": "the forge answered 502", "merge-requests": [{"id": 2, "branch": "workline/developer/3", "base": "main"}]}`
	if err := os.WriteFile(path, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	n := 0
	f := countsListings{Fake: &forge.Fake{Path: path, Repo: t.TempDir()}, n: &n}
	mrs := &openRequests{f: f}
	for _, b := range []string{"workline/developer/3", "workline/developer/4"} {
		if err := gardeningSaid(f, mrs, b, "main", onTip("main"), false); err != nil {
			t.Errorf("%s: a word taken back, the listing refused: %v, want nothing said", b, err)
		}
	}
	for _, b := range []string{"workline/developer/5", "workline/developer/6"} {
		if err := gardeningSaid(f, mrs, b, "main", "neither rebuilt nor closed", true); err == nil || err.Error() != "the forge answered 502" {
			t.Errorf("%s: a word due, the listing refused: %v, want the listing's error", b, err)
		}
	}
	if n != 1 {
		t.Errorf("the merge requests listed %d times in a run, want 1", n)
	}
}
