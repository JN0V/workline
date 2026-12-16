package tester

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/gitcmd"
)

// The curator weighs a folder of tests whose name is not ASCII and holds
// a double quote, by its path as the commit holds it: git quotes such a
// path in a list it writes line by line.
func TestPickFolderReadsAPathGitQuotes(t *testing.T) {
	repo := t.TempDir()
	odd := `tests/été "beta"/a_test.sh`
	for name, content := range map[string]string{
		"tests/plain/b_test.sh": "1\n",
		odd:                     "1\n2\n3\n",
	} {
		p := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		if _, err := gitcmd.Output(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	dir, files, _, err := pickFolder(repo, Settings{Paths: []string{"tests/**"}}, History{}, nil)
	if err != nil || dir != filepath.ToSlash(filepath.Dir(odd)) || !slices.Equal(files, []string{odd}) {
		t.Errorf("pickFolder = %q, %q, %v; want the folder of %q", dir, files, err, odd)
	}
}
