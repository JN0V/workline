package forge

import "testing"

// A comment is the engine's own only when workline's own account wrote
// it and it holds a marker (#2669): a person's quoting a marker's name
// is a person's; the same body by workline's own account is its own.
func TestEnginesNeedsAuthorAndMarker(t *testing.T) {
	t.Setenv("WORKLINE_APP_ID", "")
	quote := "Send it back: drop the `<!-- workline:verdict -->` line."
	k, err := KeptOf(&Fake{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		n    Note
		want bool
	}{
		{Note{Body: quote, Author: "dana", Insider: true}, false},
		{Note{Body: quote, Author: fakeBot, Insider: true}, true},
		{Note{Body: "Fixed, no marker.", Author: fakeBot, Insider: true}, false},
		{Note{Body: "plain", Author: "dana", Insider: true}, false},
	} {
		if got := k.Engines(c.n); got != c.want {
			t.Errorf("Engines(%q by %q) = %v, want %v", c.n.Body, c.n.Author, got, c.want)
		}
	}
	if Engines(nil, Note{Body: quote, Author: fakeBot}) {
		t.Error("Engines with no wrote = true, want false")
	}
}
