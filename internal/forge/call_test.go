package forge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeWith(t *testing.T, s FakeState) *Fake {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Fake{Path: path}
}

// Whom a call names (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act): the issue's author when a person;
// else whom CODEOWNERS names for `.workline/`; else nobody, and no error.
func TestWhom(t *testing.T) {
	f := fakeWith(t, FakeState{Issues: []FakeItem{
		{ID: 1, Title: "a person's", Author: "alice", Labels: []string{}, Comments: []FakeComment{}},
		{ID: 2, Title: "workline's own", Author: fakeBot, Labels: []string{}, Comments: []FakeComment{}},
		{ID: 3, Title: "an app's", Author: "renovate[bot]", Labels: []string{}, Comments: []FakeComment{}},
	}})
	bare := t.TempDir()
	owned := t.TempDir()
	if err := os.WriteFile(filepath.Join(owned, "CODEOWNERS"), []byte("* @everyone\n/.workline/config.yaml @dana @erin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "CODEOWNERS"), []byte("/.workline/ @team-lead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, repo string
		issue      int
		want       string
	}{
		{"the issue's author, a person", owned, 1, "alice"},
		{"workline's own issue: the settings' owner", owned, 2, "dana"},
		{"a bot's issue: the settings' owner", owned, 3, "dana"},
		{"the settings' folder owned", folder, 2, "team-lead"},
		{"no issue: the settings' owner", owned, 0, "dana"},
		{"nobody to name", bare, 2, ""},
	} {
		if got := Whom(f, c.repo, c.issue); got != c.want {
			t.Errorf("%s: Whom = %q, want %q", c.name, got, c.want)
		}
	}
}

// A call is a new comment naming the person, posted once a marker; with
// nobody to name, it holds no mention.
func TestCallOnce(t *testing.T) {
	f := fakeWith(t, FakeState{MergeRequests: []FakeItem{{ID: 2, Branch: "b", Labels: []string{}, Comments: []FakeComment{}}}})
	mr := Target{Kind: "merge-request", ID: 2}
	if err := f.Sticky(mr, "**Waiting for a person's yes**", Marker("merge-waits=feature"), true); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Call(f, mr, "alice", "put the label `workline:accepted`.", CallMarker("merge-waits=feature"), Marker("merge-waits=feature")); err != nil {
			t.Fatal(err)
		}
	}
	if err := Call(f, mr, "", "Nobody named.", CallMarker("other"), ""); err != nil {
		t.Fatal(err)
	}
	comments, err := f.Comments(mr)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 3 {
		t.Fatalf("%d comments, want the state comment and two calls: %q", len(comments), comments)
	}
	if !strings.HasPrefix(comments[1], "@alice: put the label") || strings.Contains(comments[0], "@") {
		t.Errorf("the call names alice, the state comment nobody: %q", comments)
	}
	if strings.Contains(comments[2], "@") {
		t.Errorf("a call with nobody to name holds a mention: %q", comments[2])
	}
}
