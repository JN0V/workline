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
