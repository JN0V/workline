package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRedDraftFailsInCI: a case whose red names a draft reads on a
// branch, and fails its read in CI, so it never reaches main; one naming
// an issue reads in both.
func TestRedDraftFailsInCI(t *testing.T) {
	dir := t.TempDir()
	write := func(red string) string {
		file := filepath.Join(dir, strings.NewReplacer(" ", "", ":", "", "#", "n").Replace(red)+".yaml")
		if err := os.WriteFile(file, []byte("case: x/y\nabout: z\nred: \""+red+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	draft, issue := write("draft: some-bug"), write("#12")
	for _, ci := range []string{"", "true"} {
		t.Setenv("CI", ci)
		t.Setenv("GITHUB_ACTIONS", "")
		if _, err := readCase(issue); err != nil {
			t.Errorf("CI=%q: a red naming an issue: %v", ci, err)
		}
		_, err := readCase(draft)
		switch {
		case ci == "" && err != nil:
			t.Errorf("on a branch, a red naming a draft reads: %v", err)
		case ci != "" && (err == nil || !strings.Contains(err.Error(), "open its issue")):
			t.Errorf("in CI, a red naming a draft must fail its read, got %v", err)
		}
	}
}
