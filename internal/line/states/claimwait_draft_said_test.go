package states

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// Draft said (#3186): given the developer's Draft a person holds, when
// the line reads the claim, then the issue's state comment says what
// the claim waits on, once, and mentions no one: the pull request's
// opening was the call. A Draft the developer holds, its checks still
// running, writes nothing.
func TestPersonsDraftSaidOnTheIssue(t *testing.T) {
	record := func(act string) forge.FakeComment {
		return forge.FakeComment{Body: "**The developer**'s record.\n\n<!-- workline:developer-act " + act + " -->\n<!-- workline:sticky=developer/code -->"}
	}
	capped := record(`{"act":"code","issue":3,"round":1,"caps":[{"setting":"ai-max-turns","spent":301,"allows":300}]}`)
	running := record(`{"act":"code","issue":3,"round":1}`)
	cfg := lineConfig(t, "routing: {events: {issue: [developer]}}\n")
	s, _ := cfg.State(doingState)
	for _, c := range []struct {
		name   string
		record forge.FakeComment
		want   string // in the comment written; "" none
	}{
		{"a person's", capped, "waits on its pull request #2, a Draft: its record holds a cap reached (ai-max-turns): a person marks it ready"},
		{"the developer's", running, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			data, _ := json.Marshal(forge.FakeState{
				Issues: []forge.FakeItem{{ID: 3, Title: "Multiply", Labels: []string{s.Label}, Body: "## Need\n\nI want to multiply.\n"}},
				MergeRequests: []forge.FakeItem{{ID: 2, Branch: "workline/developer/3", Title: "Multiply", Body: "Closes #3", Draft: true,
					Labels: []string{}, Comments: []forge.FakeComment{c.record}}},
			})
			path := filepath.Join(t.TempDir(), "forge.json")
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			f := &forge.Fake{Path: path, Repo: t.TempDir()}
			step := func() *StateWrite {
				t.Helper()
				is, err := f.Issue(3)
				if err != nil {
					t.Fatal(err)
				}
				st, w, done, err := claimStep(&Result{}, cfg, f, &tally{}, s, *is)
				if err != nil || !done || st != nil {
					t.Fatalf("claimStep: step %v, done %v, err %v; want the wait alone", st, done, err)
				}
				return w
			}
			w := step()
			if c.want == "" {
				if w != nil {
					t.Fatalf("wrote %+v, want nothing: the developer holds its Draft", *w)
				}
				return
			}
			if w == nil || !strings.HasPrefix(w.Record.Claim, claimSaid) || !strings.Contains(w.Claim, c.want) {
				t.Fatalf("write %+v, want its claim said: %q", w, c.want)
			}
			if err := writeState(f, cfg, f.Repo, *w, ""); err != nil {
				t.Fatal(err)
			}
			comments, err := f.Comments(forge.Target{Kind: "issue", ID: 3})
			if err != nil || len(comments) != 1 {
				t.Fatalf("comments %v (%v), want the state comment alone", comments, err)
			}
			if got := comments[0]; !strings.Contains(got, c.want) || strings.Contains(got, "@") {
				t.Errorf("state comment %q, want %q and no one mentioned", got, c.want)
			}
			if w := step(); w != nil {
				t.Errorf("wrote again %+v, want it said once", *w)
			}
		})
	}
}
