package developer

import (
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// Quoted marker heard: Given a pull request waiting for a yes, When a
// person of the project (not workline's own account) comments to send it
// back, quoting a marker name in the text, Then the next round is due and
// asks that comment.
func TestRoundDueFromAPersonsCommentQuotingAMarker(t *testing.T) {
	quote := "Send it back: drop the `<!-- workline:verdict -->` line from the output."
	f := threadForge(t, nil, []forge.FakeComment{
		{Body: quote, Author: "dana", Insider: true, ID: "502"},
	})
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := readAsked(f, kept, t.TempDir(), devmark.Act{Act: "code", Issue: 1}, forge.MergeRequest{ID: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	if keys := askedPeople(r); !slices.Equal(keys, []string{"person|502"}) || !slices.Contains(r.Heard, "502") {
		t.Errorf("asked %v, heard %v: want the person's comment quoting a marker, 502", keys, r.Heard)
	}
	for _, a := range r.Asked {
		if a.Key == "person|502" && a.Text != quote {
			t.Errorf("the comment asked: %q, want %q", a.Text, quote)
		}
	}
	mr, err := f.MergeRequest(2)
	if err != nil {
		t.Fatal(err)
	}
	due, err := RoundDue(f, t.TempDir(), mr)
	if err != nil || !due {
		t.Errorf("RoundDue = %v, %v; want a round due from the person's comment", due, err)
	}
}

// Own comments still skipped: Given a comment workline's own account
// wrote, carrying a marker, When the tick runs, Then no round runs for
// it, as today.
func TestRoundDueNotFromAnOwnCommentCarryingAMarker(t *testing.T) {
	f := threadForge(t, nil, []forge.FakeComment{
		{Body: "Fixed: it multiplies now.\n\n<!-- workline:verdict -->", Author: "workline-bot", Insider: true, ID: "503"},
	})
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := readAsked(f, kept, t.TempDir(), devmark.Act{Act: "code", Issue: 1}, forge.MergeRequest{ID: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	if keys := askedPeople(r); len(keys) != 0 || len(r.Heard) != 0 {
		t.Errorf("asked %v, heard %v: want none from workline's own comment", keys, r.Heard)
	}
	mr, err := f.MergeRequest(2)
	if err != nil {
		t.Fatal(err)
	}
	due, err := RoundDue(f, t.TempDir(), mr)
	if err != nil || due {
		t.Errorf("RoundDue = %v, %v; want no round due from workline's own comment", due, err)
	}
}
