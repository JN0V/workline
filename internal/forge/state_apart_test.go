package forge

import (
	"strings"
	"testing"
)

// The product owner's state, posted anew (Renew), stays its own comment,
// edited where it is, never folded into the state comment (#2372).
func TestStateProductOwnersStateKeptApart(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	po := Marker("sticky=product-owner/state")
	if err := f.Renew(issue, "The proposal.", po); err != nil {
		t.Fatal(err)
	}
	stateWrite(t, f, issue, "tester", "The tester's record.")
	if err := f.Sticky(issue, "The proposal, revised.", po, false); err != nil {
		t.Fatal(err)
	}
	_, it := stateItem(t, f, issue)
	if len(it.Comments) != 2 || it.Comments[0].Body != "The proposal, revised.\n\n"+po {
		t.Fatalf("the product owner's state not kept apart: %+v", it.Comments)
	}
}

// A person's edit in the browser sends \r\n: the sections they left are
// still read.
func TestStateBrowserEditKeepsSectionsRead(t *testing.T) {
	f := stateFake(t)
	issue := Target{Kind: "issue", ID: 1}
	stateWrite(t, f, issue, "reviewer", "The reviewer's record.")
	s, it := stateItem(t, f, issue)
	it.Comments[0].Body = strings.ReplaceAll(it.Comments[0].Body, "\n", "\r\n")
	it.Comments[0].Editor = "dana"
	if err := f.save(s); err != nil {
		t.Fatal(err)
	}
	k, err := ReadKept(f, issue)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := k.Last(stateMarker("reviewer")); !ok {
		t.Error("a section a browser's line endings changed is read as edited")
	}
}
