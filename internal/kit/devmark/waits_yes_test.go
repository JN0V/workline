package devmark

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// waitsFake is a forge holding one developer's pull request, #4, its
// comments and the runs on its branch's tip.
func waitsFake(t *testing.T, comments []forge.FakeComment, runs []forge.CheckRun) (forge.Forge, forge.MergeRequest) {
	t.Helper()
	branch := Branch + "1"
	state := forge.FakeState{
		MergeRequests: []forge.FakeItem{{ID: 4, Branch: branch, Title: "feat: mul for #1", Body: "Closes #1", Labels: []string{}, Comments: comments}},
		Tips:          map[string][]forge.CheckRun{branch: runs},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &forge.Fake{Path: path}, forge.MergeRequest{ID: 4, Branch: branch, Title: "feat: mul for #1", Body: "Closes #1"}
}

const waitsFeature = WaitsSaid + ": this is the developer's code for #1, a feature.\n\n<!-- workline:merge-waits=feature -->"

// Waiting for a yes frees the files; work left, or a person's word since,
// holds them (#2589).
func TestWaitsOnlyForAYes(t *testing.T) {
	green := []forge.CheckRun{{Name: "test", State: "success"}}
	finding := "**workline reviewer**\n\n<!-- workline:findings [{\"lens\":\"correctness\",\"holds\":\"blocks\",\"where\":\"lib.sh:2\",\"severity\":\"Important\",\"text\":\"mul adds.\"}] -->\n<!-- workline:record reviewed=1111111 runs=1 -->\n<!-- workline:sticky=reviewer/summary -->"
	cases := []struct {
		name     string
		comments []forge.FakeComment
		runs     []forge.CheckRun
		want     bool
	}{
		{"waits only for a yes", []forge.FakeComment{{Body: waitsFeature}}, green, true},
		{"a check red", []forge.FakeComment{{Body: waitsFeature}}, []forge.CheckRun{{Name: "test", State: "failure"}}, false},
		{"a check running", []forge.FakeComment{{Body: waitsFeature}}, []forge.CheckRun{{Name: "test", State: "pending"}}, false},
		{"no check", []forge.FakeComment{{Body: waitsFeature}}, nil, false},
		{"a reviewer's finding open", []forge.FakeComment{{Body: waitsFeature}, {Body: finding}}, green, false},
		{"a person's comment since", []forge.FakeComment{{Body: waitsFeature}, {Body: "Not this way: mul must not add.", Author: "alice", Insider: true}}, green, false},
		{"a bot's comment since", []forge.FakeComment{{Body: waitsFeature}, {Body: "Coverage 80%.", Author: "codecov", Bot: true}}, green, true},
		{"no wait said", nil, green, false},
		{"the wait edited for a head the line blocks", []forge.FakeComment{{Body: "**Waiting**: this is the developer's code for #1, but the line blocks its head.\n\n<!-- workline:merge-waits=feature -->"}}, green, false},
		{"waits on findings", []forge.FakeComment{{Body: WaitsSaid + ": the reviewer's findings are open.\n\n<!-- workline:merge-waits=findings -->"}}, green, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, mr := waitsFake(t, c.comments, c.runs)
			if got := WaitsOnlyForAYes(f, mr); got != c.want {
				t.Errorf("WaitsOnlyForAYes = %t, want %t", got, c.want)
			}
			held := Holding(f, []forge.MergeRequest{mr})
			if (len(held) == 0) != c.want {
				t.Errorf("Holding kept %d of 1, want it freed: %t", len(held), c.want)
			}
		})
	}
}

// A request not the developer's, or a draft, is never read as freed.
func TestWaitsOnlyForAYesOnlyTheDevelopers(t *testing.T) {
	f, mr := waitsFake(t, []forge.FakeComment{{Body: waitsFeature}}, []forge.CheckRun{{Name: "test", State: "success"}})
	draft := mr
	draft.Draft = true
	other := mr
	other.Branch = "feature/mine"
	for _, m := range []forge.MergeRequest{draft, other} {
		if WaitsOnlyForAYes(f, m) {
			t.Errorf("%+v read as waiting only for a yes", m)
		}
	}
	if WaitsOnlyForAYes(nil, mr) {
		t.Error("no forge read as waiting only for a yes")
	}
}
