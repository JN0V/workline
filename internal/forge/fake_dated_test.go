package forge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/base/clock"
)

// Given the line's clock fixed, as the line simulator fixes it, when the
// line comments, edits nothing but posts, renews, replies, posts on a
// pull request's lines or closes one with a word on the simulated forge, then each comment is dated on that clock, as a forge
// dates the comments it keeps: a delay counted from the line's own
// question runs on the simulator's ticks. On the machine's clock, none
// is dated, as before: a conformance case's output stays the same.
func TestFakeDatesTheLinesCommentsOnAFixedClock(t *testing.T) {
	for _, c := range []struct {
		name, clock, want string
	}{
		{"fixed", "2026-11-05T04:00:00+01:00", "2026-11-05T03:00:00Z"},
		{"the machine's", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(clock.Fixed, c.clock)
			path := filepath.Join(t.TempDir(), "forge.json")
			state := `{"issues": [{"id": 1, "title": "t"}], "merge-requests": [{"id": 2, "branch": "b", "threads": [{"path": "a.go", "line": 1, "body": "why?"}]}, {"id": 3, "branch": "c"}]}`
			if err := os.WriteFile(path, []byte(state), 0o644); err != nil {
				t.Fatal(err)
			}
			f := &Fake{Path: path}
			issue := Target{Kind: "issue", ID: 1}
			if err := f.Comment(issue, "a question", Marker("product-owner/ask")); err != nil {
				t.Fatal(err)
			}
			if err := f.Sticky(issue, "the line's state", Marker("sticky=line/state"), true); err != nil {
				t.Fatal(err)
			}
			if err := f.Renew(issue, "renewed", Marker("sticky=renewed")); err != nil {
				t.Fatal(err)
			}
			if _, err := f.OpenIssue("t", "again", Marker("again")); err != nil {
				t.Fatal(err)
			}
			if err := f.Reply(2, "1", "because"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := (fakeLines{f, "h"}).postLines(2, "h", "", newShown(), []LineComment{{Path: "a.go", Line: 2, Body: "and here"}}); err != nil {
				t.Fatal(err)
			}
			if err := f.CloseMergeRequest("c", "closed: superseded", Marker("closed")); err != nil {
				t.Fatal(err)
			}
			notes, err := f.Notes(issue)
			if err != nil {
				t.Fatal(err)
			}
			if len(notes) != 4 {
				t.Fatalf("%d comments, want 4: %+v", len(notes), notes)
			}
			for _, n := range notes {
				if n.Created != c.want {
					t.Errorf("%q dated %q, want %q", n.Body, n.Created, c.want)
				}
			}
			s, err := f.loadState()
			if err != nil {
				t.Fatal(err)
			}
			if r := s.MergeRequests[0].Threads[0].Replies; len(r) != 1 || r[0].Created != c.want {
				t.Errorf("the reply: %+v, want dated %q", r, c.want)
			}
			if th := s.MergeRequests[0].Threads; len(th) != 2 || th[1].Created != c.want {
				t.Errorf("the comment on a line: %+v, want dated %q", th, c.want)
			}
			if cs := s.MergeRequests[1].Comments; len(cs) != 1 || cs[0].Created != c.want {
				t.Errorf("the word on the closed pull request: %+v, want dated %q", cs, c.want)
			}
		})
	}
}
