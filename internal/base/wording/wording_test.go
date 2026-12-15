package wording

import "testing"

// Given ids long and short, When they are cut, Then seven characters stay,
// a shorter id whole.
func TestShort(t *testing.T) {
	for in, want := range map[string]string{
		"0123456789abcdef": "0123456",
		"0123456":          "0123456",
		"abc":              "abc",
		"":                 "",
	} {
		if got := Short(in); got != want {
			t.Errorf("Short(%q) = %q, want %q", in, got, want)
		}
	}
}

// Given counts 0, 1 and 2, When a word is chosen, Then one is for 1 alone.
func TestPlural(t *testing.T) {
	for n, want := range map[int]string{0: "issues", 1: "issue", 2: "issues"} {
		if got := Plural(n, "issue", "issues"); got != want {
			t.Errorf("Plural(%d) = %q, want %q", n, got, want)
		}
	}
}

// Given a text over lines, When it is put on one line, Then each run of
// white space is one space, and a cut keeps max characters then "…".
func TestOneLine(t *testing.T) {
	if got := OneLine("  a\tb\n\n c  "); got != "a b c" {
		t.Errorf("OneLine = %q", got)
	}
	if got := OneLineCut("é b\nc d", 3); got != "é b…" {
		t.Errorf("OneLineCut = %q", got)
	}
	if got := OneLineCut("a b", 3); got != "a b" {
		t.Errorf("OneLineCut under max = %q", got)
	}
}

// Given paths quoted by git or not, When they are read, Then a quoted one
// loses its quotes and escapes, any other stays as it is.
func TestUnquote(t *testing.T) {
	for in, want := range map[string]string{
		`"a\tb.go"`:        "a\tb.go",
		`"caf\303\251.go"`: "café.go",
		"plain.go":         "plain.go",
		`"broken`:          `"broken`,
	} {
		if got := Unquote(in); got != want {
			t.Errorf("Unquote(%q) = %q, want %q", in, got, want)
		}
	}
}
