package runner

import (
	"strings"
	"testing"
)

// A conflict carrying the files written onto from names them as they are
// stored: one git quotes on a line, one with a leading space.
func TestMergeOntoNamesConflictsGitQuotes(t *testing.T) {
	repo, run, write := gitRepo(t)
	names := []string{" lead.md", `a "b".md`}
	for _, n := range names {
		write(n, "a\n")
	}
	run("add", ".")
	run("commit", "-qm", "start")
	run("checkout", "-qb", "other")
	for _, n := range names {
		write(n, "b\n")
	}
	run("commit", "-qam", "other")
	run("checkout", "-q", "main")
	for _, n := range names {
		write(n, "c\n")
	}
	saved := run("diff", "--binary", "HEAD") + "\n"
	err := mergeOnto(repo, []string{"main"}, []string{"checkout", "-q", "-m", "other"}, saved, "other")
	if err == nil || !strings.Contains(err.Error(), "since in  lead.md, a \"b\".md:") {
		t.Errorf("mergeOnto = %v; want the conflicts named \" lead.md, a \\\"b\\\".md\"", err)
	}
}
