package landing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
)

// No false message
// Given a bug's parent closed as fixed, When its Draft is closed, Then the
// message names the merge request that carried its tests, or says no merge
// request carried them; it never says "nothing left to merge" otherwise.
func TestDraftClosedNamesTheMergeRequestOrNone(t *testing.T) {
	for _, c := range []struct {
		name    string
		closers []forge.Closer
		want    string
		never   []string
	}{
		{"a merge request closed it", []forge.Closer{{Kind: "pull-request", Ref: "#982", Text: "fix: doctor"}}, "#982", nil},
		{"none carried its tests", nil, "no merge request", []string{"nothing left to merge", "nothing is left here to merge"}},
	} {
		data, err := json.Marshal(forge.FakeState{
			Issues:        []forge.FakeItem{{ID: 5, Title: "Multiply", Body: "x", Labels: []string{"bug"}, Closed: true, Reason: "completed", ClosedBy: c.closers, Comments: []forge.FakeComment{}}},
			MergeRequests: []forge.FakeItem{{ID: 9, Branch: "workline/tester/issue-5", Base: "main", Draft: true, Labels: []string{}, Comments: []forge.FakeComment{}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "state.json")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		f := &forge.Fake{Path: path}
		res := &engine.Result{}
		settleDone(f, []string{"workline/tester/issue-5"}, nil, res)
		notes, err := f.Comments(forge.Target{Kind: "merge-request", ID: 9})
		if err != nil || len(notes) != 1 {
			t.Fatalf("%s: the Draft's comments = %q, %v; want the one closing it", c.name, notes, err)
		}
		said := strings.ToLower(notes[0])
		if !strings.Contains(said, strings.ToLower(c.want)) {
			t.Errorf("%s: the closing message %q lacks %q", c.name, notes[0], c.want)
		}
		for _, never := range c.never {
			if strings.Contains(said, never) {
				t.Errorf("%s: the closing message %q says %q", c.name, notes[0], never)
			}
		}
	}
}
