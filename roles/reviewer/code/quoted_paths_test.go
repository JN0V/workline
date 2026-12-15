package reviewer

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The line's own files a change touches are named as they are stored,
// those git quotes on a line too.
func TestLineFilesReadsNamesGitQuotes(t *testing.T) {
	repo := gitRepo(t, map[string]string{"README.md": "x\n"})
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	base := git("rev-parse", "HEAD")
	names := []string{".github/workflows/a \"b\".yml", "docs/a \"b\".md"}
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, n), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "names git quotes")
	got, err := lineFiles(repo, base, "HEAD", []string{"docs"})
	if err != nil || !slices.Equal(got, names) {
		t.Errorf("lineFiles = %q, %v; want %q", got, err, names)
	}
}
