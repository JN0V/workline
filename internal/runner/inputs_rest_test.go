package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/role"
)

// A cut points to where the rest lies
// Given a merge request whose diff is past the inputs' cap, a file cut
// and one after it,
// When the role reads its input,
// Then the cut names both files, the range's head they stand at and the
// command that reads a file's diff; the task tells an agent that reads
// files to read them in its working directory, any other that it cannot,
// and the verdict says that one's judgement did not see the rest.
func TestInputsDiffCutPointsToTheRest(t *testing.T) {
	env := mergeRequestInputsEnv(t, "")
	repo, run, write := gitRepo(t)
	env[0] = "WORKLINE_REPO=" + repo
	write("a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "first")
	run("checkout", "-q", "-b", "feature")
	write("big.txt", strings.Repeat("a line of the big file\n", diffCap/20))
	write("zz.txt", "after-the-cut\n")
	run("add", "big.txt", "zz.txt")
	run("commit", "-q", "-m", "feat: add big")
	run("checkout", "-q", "main")

	out, cuts, err := readInputs(&role.Role{Inputs: []string{"target"}}, env)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "after-the-cut") || len(cuts) != 1 {
		t.Fatalf("the diff is not cut once: %d cuts, %q", len(cuts), cuts)
	}
	c := cuts[0]
	if c.head != "feature" || strings.Join(c.files, " ") != "big.txt zz.txt" || !c.partly {
		t.Errorf("cut = head %q, files %q, partly %v; want feature, big.txt zz.txt, true", c.head, c.files, c.partly)
	}
	if want := "`git diff main...feature -- <path>` reads a file's diff"; !strings.Contains(c.String(), want) || !strings.Contains(c.String(), "`big.txt` (cut)") {
		t.Errorf("the cut does not say where the rest lies (%q): %q", want, c)
	}
	for ai, want := range map[string]string{
		"claude":         "lie in your working directory, a checkout of the range's head",
		"cmd:echo":       "You cannot read what was left out",
		"claude:opus@hi": "lie in your working directory",
	} {
		if task := leftOut(cuts, ai); !strings.Contains(task, want) || !strings.Contains(task, "  - `zz.txt`\n") {
			t.Errorf("%s: the task does not say %q nor list zz.txt: %q", ai, want, task)
		}
	}
	for ai, want := range map[string]string{"cmd:echo": "the agent reads no file: its judgement did not see the rest", "claude": "", "none": ""} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "in"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := sayInputCuts(dir, cuts, ai); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(verdict.Cuts(dir), "\n")
		if want == "" && strings.Contains(got, "did not see") || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: the verdict says %q; want %q", ai, got, want)
		}
	}
}

// A file the range deletes, left out of a cut diff, is listed as deleted:
// an agent that reads files is not sent to read it in the head's tree.
func TestInputsDiffCutMarksAFileDeleted(t *testing.T) {
	env := mergeRequestInputsEnv(t, "")
	repo, run, write := gitRepo(t)
	env[0] = "WORKLINE_REPO=" + repo
	write("gone.txt", "to delete\n")
	run("add", "gone.txt")
	run("commit", "-q", "-m", "first")
	run("checkout", "-q", "-b", "feature")
	write("big.txt", strings.Repeat("a line of the big file\n", diffCap/20))
	run("add", "big.txt")
	run("rm", "-q", "gone.txt")
	run("commit", "-q", "-m", "feat: add big, delete gone")
	run("checkout", "-q", "main")

	_, cuts, err := readInputs(&role.Role{Inputs: []string{"target"}}, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(cuts) != 1 || strings.Join(cuts[0].files, " ") != "big.txt gone.txt" {
		t.Fatalf("cuts %q", cuts)
	}
	task := leftOut(cuts, "claude")
	if !strings.Contains(task, "  - `big.txt` (cut)\n") || !strings.Contains(task, "  - `gone.txt` (deleted by the range: not in the head's tree, its diff alone reads it)\n") {
		t.Errorf("the task does not mark gone.txt deleted: %q", task)
	}
}
