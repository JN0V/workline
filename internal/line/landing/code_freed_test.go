package landing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// The waiting comment says the files are free only on the test the
// developer's pick reads (devmark.WaitsOnlyForAYes, #2589): no finding
// open and every check on the tip green; a check red, running or unread
// holds them, and the comment says nothing of it.
func TestFreedSaidOnlyWhenThePickFreesIt(t *testing.T) {
	branch := devmark.Branch + "3"
	cases := []struct {
		name string
		runs []forge.CheckRun
		open []string
		want bool
	}{
		{"every check green, no finding", []forge.CheckRun{{Name: "test", State: "success"}}, nil, true},
		{"a finding open", []forge.CheckRun{{Name: "test", State: "success"}}, []string{"blocks correctness `README.md:1`: the title is wrong."}, false},
		{"a check red", []forge.CheckRun{{Name: "test", State: "failure"}}, nil, false},
		{"a check running", []forge.CheckRun{{Name: "test", State: "pending"}}, nil, false},
		{"no check read", nil, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := forge.FakeState{Tips: map[string][]forge.CheckRun{branch: c.runs}}
			data, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "forge.json")
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			w := weighed{mr: forge.MergeRequest{ID: 2, Branch: branch}}
			got := freed(&forge.Fake{Path: path}, w, devmark.Merge{Issue: 3, Open: c.open})
			if said := strings.Contains(got, devmark.FreedSaid); said != c.want {
				t.Errorf("freed said: %t, want %t (%q)", said, c.want, got)
			}
		})
	}
}
