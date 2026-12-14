package productowner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

// A file whose name is not ASCII is tracked under its path as the commit
// holds it, not as git quotes it, whatever the repository's own quoting.
func TestTrackedFilesHoldsANonASCIIPath(t *testing.T) {
	repo := t.TempDir()
	const file = "docs/été.md"
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, file), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.quotePath", "true"}, {"add", "."}} {
		if _, err := gitcmd.Output(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	if got := trackedFiles(repo); !got[file] || !folders(got)["docs"] {
		t.Errorf("trackedFiles = %v, want %q", got, file)
	}
}
