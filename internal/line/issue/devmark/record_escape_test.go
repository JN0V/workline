package devmark

import "testing"

// A record still read
// Given a record on the forge holding a `\^[` escape,
// When the next round reads it,
// Then it is read (the escape tolerated or stripped), and the round runs.
func TestReadActToleratesAnEscape(t *testing.T) {
	body := "**The developer's record**\n\n<!-- " + ActMark + " " +
		`{"act":"code","issue":7,"round":2,"proof":{"result":"red","unsorted":"base: \^[[31mFAIL\^[[0m stopped"}}` +
		" -->"
	a, ok := ReadAct(body)
	if !ok {
		t.Fatalf("a record holding a \\^[ escape is not read: %q", body)
	}
	if a.Act != "code" || a.Issue != 7 || a.Round != 2 {
		t.Errorf("record read as %+v, want act code, issue 7, round 2", a)
	}
}
