package documentalist

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// quotedRepo is a repository on main, run's git and write's file at hand.
func quotedRepo(t *testing.T) (string, func(args ...string) string, func(p, s string)) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("README.md", "# R\n")
	run("add", ".")
	run("commit", "-qm", "start")
	return repo, run, write
}

// A page git quotes, its reader task closed by a person, is held: the
// task's files are read as they are stored.
func TestReaderDeclinedReadsAPageGitQuotes(t *testing.T) {
	t.Setenv("WORKLINE_OPEN_MERGE_REQUESTS", "1")
	t.Setenv("WORKLINE_FORGE", "")
	repo, run, write := quotedRepo(t)
	const doc = `docs/a "b".md`
	page := "# Guide\n\nOne long paragraph.\n"
	write(doc, page)
	run("add", ".")
	run("commit", "-qm", "docs: a guide")
	run("checkout", "-qb", "workline/documentalist/reader-docs-a-b-md")
	write(doc, "# Guide\n\n- One.\n- Paragraph.\n")
	run("commit", "-qam", "docs: read it for its reader")
	run("checkout", "-q", "main")
	declined, said := readerDeclined(repo, waiting{}, map[string]string{doc: page})
	if declined[doc] == "" || said != "" {
		t.Errorf("declined %q, said %q; want %s held", declined, said, doc)
	}
}

// A page over its budget renamed to a name git quotes is read under its
// old name on the base: not taken over.
func TestTakenOverReadsARenameGitQuotes(t *testing.T) {
	repo, run, write := quotedRepo(t)
	long := "# Long\n\n" + strings.Repeat("A line.\n", 10)
	write("docs/old.md", long)
	run("add", ".")
	run("commit", "-qm", "docs: a long page")
	run("checkout", "-qb", "b")
	const doc = `docs/a "b".md`
	run("mv", "docs/old.md", doc)
	run("commit", "-qm", "docs: rename it")
	b := Budgets{DocLines: 4}
	key := ""
	for _, p := range budgets(Tree{Docs: map[string]string{doc: long}}, b) {
		if p.Rule == "doc-too-long" {
			key = p.Key
		}
	}
	if key == "" {
		t.Fatal("the page is not over its budget")
	}
	if takenOver(repo, "main..b", doc, long, key, b) {
		t.Errorf("takenOver(%s) = true; want false: over its budget on the base, as docs/old.md", doc)
	}
}

// A file added with a leading space, first of the list, keeps it; so does
// one tracked.
func TestAddedAndTrackedKeepALeadingSpace(t *testing.T) {
	repo, run, write := quotedRepo(t)
	write(" lead.md", "x\n")
	write(`docs/a "b".md`, "x\n")
	run("add", ".")
	run("commit", "-qm", "add")
	added, err := addedFiles("HEAD~1..HEAD", repo)
	if err != nil || !added[" lead.md"] || !added[`docs/a "b".md`] {
		t.Errorf("addedFiles = %v, %v; want \" lead.md\" and docs/a \"b\".md", added, err)
	}
	tracked, err := trackedFiles(repo)
	if err != nil || !tracked[" lead.md"] {
		t.Errorf("trackedFiles = %v, %v; want \" lead.md\"", tracked, err)
	}
	tree, err := loadTree(repo, []string{"**/*.md", "*.md"})
	if err != nil || !tree.Files[" lead.md"] {
		t.Errorf("loadTree's files = %v, %v; want \" lead.md\"", tree.Files, err)
	}
}

// The files a range touched are named as git stores them: a quote, a
// leading or a trailing space kept, a file whose name reads as a commit
// header taken as a file.
func TestRangeFilesReadsNamesAsStored(t *testing.T) {
	repo, run, write := quotedRepo(t)
	names := []string{" lead.md", `docs/a "b".md`, "commit abc", "z.md "}
	for _, n := range names {
		write(n, "x\n")
	}
	run("add", ".")
	run("commit", "-qm", "add")
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in", "input"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "input", "range"), []byte("HEAD~1..HEAD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	touched, ranged, err := rangeFiles(runDir, repo)
	if err != nil || !ranged {
		t.Fatalf("rangeFiles = %v, %v, %v", touched, ranged, err)
	}
	for _, n := range names {
		if !touched[n] {
			t.Errorf("rangeFiles = %#v; want %q touched", touched, n)
		}
	}
	if len(touched) != len(names) {
		t.Errorf("rangeFiles = %#v; want only %q", touched, names)
	}
}

// TestRangeFilesReadsAMergesOwnNames: Given a merge that adds a file of
// its own named with a leading newline, When rangeFiles reads the merge,
// Then the name keeps its newline: git puts none before a merge's first
// file.
func TestRangeFilesReadsAMergesOwnNames(t *testing.T) {
	repo, run, write := quotedRepo(t)
	write("base.txt", "x\n")
	run("add", ".")
	run("commit", "-qm", "base")
	run("checkout", "-qb", "side")
	write("side.txt", "x\n")
	run("add", ".")
	run("commit", "-qm", "side")
	run("checkout", "-q", "-")
	write("main.txt", "x\n")
	run("add", ".")
	run("commit", "-qm", "main")
	run("merge", "-q", "--no-commit", "side")
	names := []string{"\nnl.txt", `ev "il".txt`}
	for _, n := range names {
		write(n, "x\n")
	}
	run("add", ".")
	run("commit", "-qm", "merge")
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in", "input"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", "input", "range"), []byte("HEAD~1..HEAD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	touched, ranged, err := rangeFiles(runDir, repo)
	if err != nil || !ranged {
		t.Fatalf("rangeFiles = %v, %v, %v", touched, ranged, err)
	}
	for _, n := range names {
		if !touched[n] {
			t.Errorf("rangeFiles = %#v; want %q touched", touched, n)
		}
	}
}
