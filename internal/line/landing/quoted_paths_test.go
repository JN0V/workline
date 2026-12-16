package landing

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/contract"
)

// A file git quotes on a line is named by landing's readers as it is
// stored: changed by both sides, a docs-only commit of workline's, a
// fork's guarded file, a file changed past a candidate tried.
func TestLandingReadsNamesGitQuotes(t *testing.T) {
	repo, run, write := gitRepo(t)
	put := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		write(p, s)
	}
	const doc, flow, code = `docs/a "b".md`, `.github/workflows/a "b".yml`, `src/a "b".go`
	put(doc, "# A\n")
	run("add", ".")
	run("commit", "-qm", "start")
	start := run("rev-parse", "HEAD")

	put(doc, "# A\n\nOne.\n")
	run("commit", "-qam", "docs: one", "--trailer", "Workline-Role: documentalist")
	if role := OwnCommit(repo, "HEAD", "main"); role != "documentalist" {
		t.Errorf("OwnCommit of a commit changing %s alone = %q, want documentalist", doc, role)
	}
	run("checkout", "-qb", "side", start)
	put(doc, "# A\n\nTwo.\n")
	run("commit", "-qam", "docs: two")
	both, err := changedByBoth(repo, "side", "main")
	if err != nil || !slices.Equal(both, []string{doc}) {
		t.Errorf("changedByBoth = %q, %v; want %q", both, err, []string{doc})
	}

	put(flow, "on: push\n")
	put(code, "package src\n")
	run("add", ".")
	run("commit", "-qm", "ci and code")
	r := contract.NewRegistry()
	r.Join("fixture-coder", contract.Role{Code: &contract.Code{Guarded: func(string, string) func(string) string {
		return func(p string) string {
			if strings.HasPrefix(p, ".github/") {
				return "ci-file"
			}
			return ""
		}
	}}})
	t.Cleanup(contract.UseForTest(r))
	if got := forkGuarded(repo, start, "side"); got != flow {
		t.Errorf("forkGuarded = %q, want %q", got, flow)
	}
	if got, err := untried(repo, "side~1", "side"); err != nil || got != "`"+flow+"`, `"+code+"`" {
		t.Errorf("untried = %q, %v; want %q", got, err, "`"+flow+"`, `"+code+"`")
	}
}

// A record-only branch whose doc git quotes, the doc changed on main
// since, is closed naming the doc as it is stored.
func TestFollowNamesADocGitQuotes(t *testing.T) {
	repo, run, write := gitRepo(t)
	const doc = `docs/a "b".md`
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# A\n\nOne.\n\nTwo.\n\nThree.\n\nFour.\n"
	write(doc, "---\nchecked: 111\n---\n"+body)
	run("add", ".")
	run("commit", "-qm", "docs: a")
	const branch = "workline/documentalist/judged"
	run("checkout", "-qb", branch)
	write(doc, "---\nchecked: 111\njudged: 222\n---\n"+body)
	run("commit", "-qam", "docs: judged", "-m", runner.OwnTrailer+": documentalist")
	run("checkout", "-q", "main")
	write(doc, "---\nchecked: 111\n---\n"+strings.Replace(body, "Four.", "Five.", 1))
	run("commit", "-qam", "docs: five")
	f, err := followMay(repo, "main", branch, "documentalist", true, true)
	if want := "main changed " + doc + " since"; err != nil || f.Rule != "closed" || !strings.Contains(f.Message, want) {
		t.Errorf("followMay = %+v, %v; want closed, saying %q", f, err, want)
	}
}
