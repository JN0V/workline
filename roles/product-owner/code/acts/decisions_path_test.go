package acts

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

// A decision record whose name is not ASCII is found by its path as the
// commit holds it, not as git quotes it, whatever the repository's own
// quoting.
func TestDecisionsFindsANonASCIIPath(t *testing.T) {
	repo := t.TempDir()
	const adr = "docs/adr/0042-été.md"
	if err := os.MkdirAll(filepath.Join(repo, "docs/adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, adr), []byte("# 42\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.quotePath", "true"}, {"add", "."}} {
		if _, err := gitcmd.Output(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	if got := Decisions(repo); got[42] != adr {
		t.Errorf("Decisions = %v, want 42: %q", got, adr)
	}
}
