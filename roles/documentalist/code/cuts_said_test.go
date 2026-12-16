package documentalist

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Short names said: Given a doc writing `-v` and `listing`, When a
// commit to its source removes a line with `-v` alone, Then the doc is
// not made suspect by the names it writes, and that commit is the one
// shortNames and passedByNames say, the shorter name not looked for.
func TestShortNamesSaidWhereTheyPass(t *testing.T) {
	if got := shortNames("Run `tool -v` to see the `listing`."); !slices.Equal(got, []string{"-v"}) {
		t.Fatalf("short names %q", got)
	}
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("flag(\"-v\")\nother()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "start")
	checked := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("other()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-qam", "drop the flag")
	names := docNames("Run `tool -v` to see the `listing`.")
	if names["v"] || !names["listing"] {
		t.Fatalf("names %v", names)
	}
	passed := passedByNames(repo, checked, "HEAD", "main.go", names)
	if len(passed) != 1 || !strings.HasSuffix(passed[0], "drop the flag") {
		t.Errorf("passed %q: want the commit dropping -v", passed)
	}
}

// Short paragraphs counted: Given a doc with a paragraph under min-words
// and one over it, When its paragraphs are read for duplicates, Then one
// is compared and the other is counted as not compared.
func TestParagraphsCountTheShortOnes(t *testing.T) {
	long := strings.Repeat("word ", 12)
	paras, short := paragraphs(Tree{Docs: map[string]string{"a.md": "# A\n\nshort one here\n\n" + long + "\n"}}, Duplicates{MinWords: 10, Similarity: 0.8})
	if len(paras) != 1 || short != 1 {
		t.Errorf("compared %d, short %d: want 1 and 1", len(paras), short)
	}
}
