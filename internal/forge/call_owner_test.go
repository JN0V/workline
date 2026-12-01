package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The right person
// Given workline's own issue and a CODEOWNERS with an optional section owning the settings,
// When the call's person is chosen,
// Then the first non-optional owner is named; with an optional owner alone, nobody.
func TestWhomNamesNoOptionalOwner(t *testing.T) {
	f := fakeWith(t, FakeState{Issues: []FakeItem{
		{ID: 1, Title: "workline's own", Author: fakeBot, Labels: []string{}, Comments: []FakeComment{}},
	}})
	write := func(content string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "CODEOWNERS"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	both := write("^[Optional] @opt-owner\n/.workline/\n[Settings] @lead\n/.workline/\n")
	optionalAlone := write("^[Optional] @opt-owner\n/.workline/\n")
	for _, c := range []struct {
		name, repo, want string
	}{
		{"an optional section before the settings' owner", both, "lead"},
		{"an optional owner alone", optionalAlone, ""},
	} {
		if got := Whom(f, c.repo, 1); got != c.want {
			t.Errorf("%s: Whom = %q, want %q", c.name, got, c.want)
		}
		if got := SettingsOwner(f, c.repo); got != c.want {
			t.Errorf("%s: SettingsOwner = %q, want %q", c.name, got, c.want)
		}
	}
}

// The link holds
// Given a state comment asking a yes, not the first comment of the pull request,
// When the call is posted,
// Then it holds a link to the state comment's address, not another comment's.
func TestCallLinksTheStateComment(t *testing.T) {
	f := fakeWith(t, FakeState{MergeRequests: []FakeItem{{ID: 2, Branch: "b", Labels: []string{}, Comments: []FakeComment{}}}})
	mr := Target{Kind: "merge-request", ID: 2}
	if err := f.Comment(mr, "An earlier comment.", Marker("earlier")); err != nil {
		t.Fatal(err)
	}
	if err := f.Sticky(mr, "**Waiting for a person's yes**", Marker("merge-waits=feature"), true); err != nil {
		t.Fatal(err)
	}
	if err := Call(f, mr, "alice", "put the label `workline:accepted`.", CallMarker("merge-waits=feature"), Marker("merge-waits=feature")); err != nil {
		t.Fatal(err)
	}
	comments, err := f.Comments(mr)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 3 {
		t.Fatalf("%d comments, want the earlier one, the state comment and the call: %q", len(comments), comments)
	}
	if !strings.Contains(comments[2], "[its comment](https://forge.example/issues/2#comment-2)") {
		t.Errorf("the call does not link the state comment's address: %q", comments[2])
	}
}
