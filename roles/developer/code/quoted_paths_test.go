package developer

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// quotedNames are names git quotes on a line, or a first name a trim
// would cut: each reader sees them as they are stored.
var quotedNames = []string{" lead.go", "src/a \"b\".go", "src/back\\slash.go"}

// quotedBranch is a repository whose branch b adds quotedNames past main.
func quotedBranch(t *testing.T) string {
	t.Helper()
	repo := gitRepo(t, map[string]string{"README.md": "x\n"})
	gitIn(t, repo, "checkout", "-q", "-b", "b")
	for _, n := range quotedNames {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, n), []byte("package src\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-qm", "names git quotes")
	return repo
}

func holdsAll(t *testing.T, what string, got []string) {
	t.Helper()
	for _, n := range quotedNames {
		if !slices.Contains(got, n) {
			t.Errorf("%s = %q: %q missing", what, got, n)
		}
	}
}

func TestDeveloperReadsNamesGitQuotes(t *testing.T) {
	repo := quotedBranch(t)
	holdsAll(t, "draftCode", draftCode(repo, "main", "b", Bounds{}))
	files, ok := changedFiles(repo, true, forge.MergeRequest{Here: true, Branch: "b", Base: "main"})
	if !ok {
		t.Fatal("changedFiles: not read")
	}
	holdsAll(t, "changedFiles", files)
	holdsAll(t, "repoFiles", repoFiles(repo))
	brought, err := broughtBy(repo, "main", "b")
	if err != nil {
		t.Fatal(err)
	}
	holdsAll(t, "broughtBy", brought)
}
