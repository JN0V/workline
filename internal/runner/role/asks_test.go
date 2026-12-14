package role

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// asks is how often a run asks again: once unset, its number set; a
// number below 0 is refused when the role loads.
func TestAsks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(extra string) {
		if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte("contract: 1\nname: r\nintentions: [patch]\n"+extra), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for extra, want := range map[string]int{"": 1, "asks: 0\n": 1, "asks: 3\n": 3} {
		write(extra)
		if r, err := Load(dir, "r"); err != nil || r.MaxAsks() != want {
			t.Errorf("%q: %v, %v, want %d asks", extra, r, err, want)
		}
	}
	write("asks: -1\n")
	if _, err := Load(dir, "r"); err == nil || !strings.Contains(err.Error(), "asks -1") {
		t.Errorf("asks -1: %v, want it refused", err)
	}
}
