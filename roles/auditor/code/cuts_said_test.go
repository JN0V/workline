package auditor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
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
// reads, When it is cut for the judge, Then the cut is said in it, with
// the command that reads it whole, and that the judge cannot.
func TestCutDiffSaysItsCut(t *testing.T) {
	long := strings.Repeat("+x\n", diffChars)
	got := cutDiff(long, "git show abc1234")
	if !strings.Contains(got, "(cut: the diff takes more than") || !strings.Contains(got, "`git show abc1234` reads whole") ||
		!strings.Contains(got, unreadRest) || len(got) > diffChars+300 {
		t.Errorf("cut diff of %d characters: %q", len(got), got[len(got)-min(len(got), 300):])
	}
}

// A quote past the diff's cut is found, whatever the act: Given a
// curator's removal whose diff is longer than its judge reads, When the
// judge quotes a line past the cut, Then the quote is found and the act
// is false.
func TestQuotePastTheDiffCutFound(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "a_test.go"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("package a\n")
	run("add", ".")
	run("commit", "-qm", "base")
	write("package a\n" + strings.Repeat("// filler line of the test file\n", diffChars/20) + "// the last test kept\n")
	run("commit", "-qam", "test: curate")
	rd := &reader{o: Options{Repo: repo}}
	m := &material{holds: "true"}
	if said := rd.testerMaterial(&Act{Kind: "removal", Ref: "!7", Commit: run("rev-parse", "HEAD"), tester: &testerAct{body: "proof"}}, m); said != "" {
		t.Fatal(said)
	}
	if d := m.find("diff"); d == nil || strings.Contains(d.text, "the last test kept") || !strings.Contains(d.full, "the last test kept") {
		t.Fatalf("the diff item: %+v", d)
	}
	a := &Act{}
	settle(a, m, []intent.Intention{
		{Kind: "claim", Value: map[string]any{"source": map[string]any{"path": "diff", "quote": "the last test kept"}}},
		{Kind: "note", Value: "false: it keeps one"},
	})
	if a.Verdict != "false" {
		t.Errorf("a quote past the cut: %s %q, unproven %+v", a.Verdict, a.Why, a.Unproven)
	}
}
