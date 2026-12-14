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
