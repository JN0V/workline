package auditor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Files past the share are named, their quotes still found: Given two
// files and lines for one, When the code is read for a judge, Then the
// second is named, none of its lines shown, and its text kept whole for
// a quote.
func TestCodeAtNamesTheFilesPastItsLines(t *testing.T) {
	repo := t.TempDir()
	for f, text := range map[string]string{"src/a.go": "package src\n\nfunc A() {}\n", "src/b.go": "package src\n\nfunc B() {}\n"} {
		p := filepath.Join(repo, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "base"}} {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	items := codeAt(repo, "HEAD", []string{"src"}, 3)
	if len(items) != 2 || items[1].name != "src/b.go" || !strings.Contains(items[1].text, "not shown") || !strings.Contains(items[1].full, "func B()") {
		t.Errorf("codeAt = %+v: want b.go named, its text kept", items)
	}
}

// The diff's quotes found whole: Given a diff longer than its judge
// reads, When it is cut for the judge, Then the cut is said in it.
func TestCutDiffSaysItsCut(t *testing.T) {
	long := strings.Repeat("+x\n", diffChars)
	if got := cutDiff(long); !strings.Contains(got, "(cut: the diff takes more than") || len(got) > diffChars+100 {
		t.Errorf("cut diff of %d characters", len(got))
	}
}
