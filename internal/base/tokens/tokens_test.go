package tokens

import "testing"

func TestTokensSaidShort(t *testing.T) {
	for n, want := range map[int]string{950: "950", 10500: "10.5k", 400000: "400k", 1600000: "1.6M", 156200: "156.2k"} {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %q, want %q", n, got, want)
		}
	}
}
