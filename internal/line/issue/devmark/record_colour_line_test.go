package devmark

import (
	"strings"
	"testing"
)

// A record keeps a test's quoted output with no colour code, and an
// escaped backslash in its text as it is (#2575).
func TestLineDropsColourCodes(t *testing.T) {
	a := Act{Act: "code", Issue: 7, Proof: &Proof{Result: "red", Unsorted: "base: \x1b[31mFAIL\x1b[0m stopped \x1b; a \\u001b path"}}
	line := a.Line()
	for _, c := range []string{"\x1b", `\u001b[`, "[31m", "[0m"} {
		if strings.Contains(line, c) {
			t.Errorf("the line holds %q: %s", c, line)
		}
	}
	got, ok := ReadAct(line)
	if !ok {
		t.Fatalf("the line does not read: %s", line)
	}
	if want := "base: FAIL stopped ; a \\u001b path"; got.Proof.Unsorted != want {
		t.Errorf("unsorted read %q, want %q", got.Proof.Unsorted, want)
	}
}

// A valid record holding an escaped backslash before ^[ reads as it is.
func TestReadActKeepsAnEscapedBackslash(t *testing.T) {
	a, ok := ReadAct("<!-- " + ActMark + ` {"act":"code","issue":1,"body":"a\\^[b"} -->`)
	if !ok || a.Body != `a\^[b` {
		t.Errorf("read %+v, %v; want body a\\^[b", a, ok)
	}
}
