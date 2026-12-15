package wake

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// What a range and each first parent changed are named as they are
// stored: a name git quotes on a line, one with a leading space, one
// starting with a newline after a commit's hash.
func TestChangedAndFirstParentsReadNamesGitQuotes(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "start")
	before := run("rev-parse", "HEAD")
	names := []string{"\nnl.md", " lead.md", "docs/adr/a \"b\".md"}
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, n), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("add", ".")
	run("commit", "-qm", "names git quotes")
	after := run("rev-parse", "HEAD")
	g := gitIn(repo)
	changed, err := g.changed(before, after)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range changed {
		if c.status != "A" {
			t.Errorf("%q: status %q, want A", c.path, c.status)
		}
		got = append(got, c.path)
	}
	if !slices.Equal(got, names) {
		t.Errorf("changed = %q, want %q", got, names)
	}
	parents := g.firstParents(after, time.Now().Add(-time.Hour))
	if files := parents[after]; !slices.Equal(files, names) {
		t.Errorf("firstParents[%s] = %q, want %q", after, files, names)
	}
	if files, ok := parents[before]; !ok || len(files) != 0 {
		t.Errorf("firstParents[%s] = %q, %v; want none, listed", before, files, ok)
	}
}
