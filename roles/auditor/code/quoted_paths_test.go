package auditor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/line/issue/docmark"
)

// A doc git quotes on a line, its `checked` moved by the documentalist,
// is vouched for; a folder's file git quotes is shown whole.
func TestAuditorReadsNamesGitQuotes(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const doc, code = `docs/a "b".md`, `src/a "b".go`
	run("init", "-q", "-b", "main")
	write(doc, "---\nsources: [src]\nchecked: 000\n---\n# A\n")
	write(code, "package src\n")
	run("add", ".")
	run("commit", "-qm", "start")
	write(doc, "---\nsources: [src]\nchecked: 111\n---\n# A\n")
	run("commit", "-qam", "docs: check it", "--trailer", "Workline-Role: documentalist")
	c := run("rev-parse", "HEAD")

	got, err := vouched(repo, docmark.SampleView{Docs: []string{"docs/**"}}, []string{c}, &heads{})
	if err != nil || len(got) != 1 || got[0].doc != doc {
		t.Errorf("vouched = %+v, %v; want %s", got, err, doc)
	}
	items := codeAt(repo, "HEAD", []string{"src"}, 100)
	if len(items) != 1 || items[0].name != code {
		t.Errorf("codeAt(src) = %+v; want %s", items, code)
	}

	write(code, "package src\n\nfunc A() {}\n")
	run("commit", "-qam", "test: curate")
	rd := &reader{o: Options{Repo: repo}}
	m := &material{}
	if said := rd.testerMaterial(&Act{Kind: "removal", Ref: "!7", Commit: run("rev-parse", "HEAD"), tester: &testerAct{body: "proof"}}, m); said != "" {
		t.Fatal(said)
	}
	if last := m.items[len(m.items)-1]; last.name != code {
		t.Errorf("removal's last item = %q; want %s, as it reads after", last.name, code)
	}
}
