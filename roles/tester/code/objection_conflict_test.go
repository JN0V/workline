package tester

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
)

// An answer on a conflict: the base merged into the Draft's head, git's
// markers in the file both changed; the tester's own frozen lines held
// whole whatever of the base's is beside them; the merge another file of
// its own came clean from, read as the merge holds it.
func TestAnswerWithMain(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(files map[string]string) string {
		t.Helper()
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-q", "-m", "a commit")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	base := commit(map[string]string{"spec.sh": "one\n", "other.sh": "1\n2\n3\n4\n"})
	git("checkout", "-q", "-b", "workline/tester/issue-1")
	commit(map[string]string{"spec.sh": "one\nown a\nown b\n", "other.sh": "1\n2\n3\n4\nown\n"})
	git("checkout", "-q", "main")
	main := commit(map[string]string{"spec.sh": "one\nmain\n", "other.sh": "main\n1\n2\n3\n4\n"})
	git("checkout", "-q", "workline/tester/issue-1")

	a := answer{Record: draftRecord{Issue: 1, Base: base, Files: map[string]string{"spec.sh": git("rev-parse", "HEAD:spec.sh"), "other.sh": git("rev-parse", "HEAD:other.sh")}}}
	if err := a.withMain(&forge.Local{Repo: repo}, repo, "main"); err != nil {
		t.Fatal(err)
	}
	if a.Main != main || !slices.Equal(a.Conflicts, []string{"spec.sh"}) {
		t.Fatalf("withMain: %s in conflict in %v; want %s in spec.sh", a.Main, a.Conflicts, main)
	}
	if got := git("show", a.Merged+":spec.sh"); !strings.Contains(got, "<<<<<<<") || !strings.Contains(got, "main") || !strings.Contains(got, "own a") {
		t.Errorf("both sides of spec.sh = %q", got)
	}
	for content, kept := range map[string]bool{
		"one\nown a\nown b\nmain\n": true,
		"one\nmain\nown a\nown b\n": true,
		"one\nown a\nmain\n":        false,
		"one\nmain\n":               false,
	} {
		if lost, err := a.ownKept(repo, "spec.sh", content); err != nil || (lost == "") != kept {
			t.Errorf("ownKept(%q) = %q, %v; want kept %v", content, lost, err, kept)
		}
	}
	clean, err := a.mergedClean(repo)
	if err != nil || len(clean) != 1 {
		t.Fatalf("mergedClean = %v, %v; want other.sh alone", clean, err)
	}
	if m := clean[0].Value.(map[string]any); m["file"] != "other.sh" || m["content"] != "main\n1\n2\n3\n4\nown\n" {
		t.Errorf("mergedClean = %v", m)
	}

	// The Draft holds the base already: an objection as any.
	git("checkout", "-q", "-B", "held", "main")
	held := answer{}
	if err := held.withMain(&forge.Local{Repo: repo}, repo, "main"); err != nil || held.Main != "" {
		t.Errorf("a Draft that holds the base: %q, %v; want nothing merged", held.Main, err)
	}
}

// Both sides cannot hold: the issue goes to a person, told what to decide.
func TestContradictsAsksAPerson(t *testing.T) {
	a := answer{Issue: 3, MR: 1, Thread: "7", URL: "https://forge.example/t7", Author: "dana", Base: "main", Conflicts: []string{"spec.sh"}}
	out, v := a.contradicts("main asks 2,\nmine asks 8")
	if v.Status != verdict.Pass || len(v.Findings) != 1 || v.Findings[0].Rule != "conflict-contradicts" {
		t.Errorf("verdict = %+v", v)
	}
	call := out[0].Value.(map[string]any)
	body, _ := call["body"].(string)
	for _, want := range []string{"@dana, please decide which of the two tests holds.", "`main`'s, in conflict in `spec.sh`", "> main asks 2,\n> mine asks 8", "https://forge.example/t7"} {
		if !strings.Contains(body, want) {
			t.Errorf("the call lacks %q:\n%s", want, body)
		}
	}
	if call["issue"] != 3 {
		t.Errorf("the call is on %v, want issue 3", call["issue"])
	}
}
