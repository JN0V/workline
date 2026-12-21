package productowner

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/roles/product-owner/code/acts"
)

// actNamed matches an act of the role named in backticks: an order to
// the agent when the engine writes it into the task (#3201).
var actNamed = regexp.MustCompile("`(" + strings.Join(append(append([]string{}, acts.Kinds...), "correct"), "|") + ")`")

// A held issue: Given an issue the reviewer holds on a person's
// Validation, When the task is written, Then it says the round, how many
// findings are open, in which sections and whose each is, and no
// sentence tells the agent which act to give.
func TestSpecFindingsStateFacts(t *testing.T) {
	body := "## Need\n\nThe report counts every sale.\n\n## Validation\n\n- **A day:** Given three sales, When Ann opens it, Then she counts three.\n\n---\n\n## Verification\n\nA test.\n\n## Scope\n\n`src/export/csv.go`\n"
	is := forge.Issue{ID: 9, Title: "Rows lost", Author: "ann", Body: body}
	r := &record.SpecReview{Body: record.BodyDigest(body), Round: 2, Open: 3, In: []string{"Validation", "Scope", "Verification"}}
	for _, accepted := range []bool{false, true} {
		if accepted {
			is.Labels = []string{record.LabelAccepted}
		}
		got := specFindings(is, &record.State{}, nil, r)
		for _, want := range []string{
			"round 2: 3 important open, in Validation, Scope, Verification.",
			"Sections yours to rewrite: Scope.",
			"Validation: a person's, never written over",
			"Verification: the tester's",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("accepted %v: the task does not say %q:\n%s", accepted, want, got)
			}
		}
		if accepted != strings.Contains(got, "a person accepted the issue") {
			t.Errorf("accepted %v: the task says it wrong:\n%s", accepted, got)
		}
		if act := actNamed.FindString(got); act != "" {
			t.Errorf("accepted %v: the task names the act %s:\n%s", accepted, act, got)
		}
	}
}

// A comment after a question: Given a person's comment written after the
// role's question, When the task is written, Then it says a person
// commented since, who and when, and does not call it an answer.
func TestExchangeSaysWhoCommentedSince(t *testing.T) {
	is := forge.Issue{ID: 9, Title: "Rows lost", Author: "ann", Body: "## Need\n\nEvery row."}
	ask := forge.Note{Body: "@ann, to refine this issue: which rows?\n\n<!-- workline:product-owner/ask -->"}
	reply := forge.Note{Author: "ann", Insider: true, Body: "Thanks, I will look.", Created: "2026-10-09T09:41:00Z"}
	for _, c := range []struct {
		notes []forge.Note
		want  string
	}{
		{[]forge.Note{ask}, "Written to its reporter: 1 of 3 times; no comment since the last.\n"},
		{[]forge.Note{ask, reply}, "Written to its reporter: 1 of 3 times; a comment since the last, from @ann on 2026-10-09 at 09:41Z.\n"},
	} {
		var b strings.Builder
		writeIssue(&b, "product-owner", 3, is, &record.State{}, c.notes, nil, map[int]bool{}, nil, "")
		got := b.String()
		if !strings.Contains(got, c.want) || strings.Contains(got, "answered") {
			t.Errorf("the exchange is not said as a fact, want %q:\n%s", c.want, got)
		}
	}
}

// A person's comment: Given a person's comments not read before, When the
// task is written, Then each is quoted with who and when, and the task
// tells no act: the rule is the instruction's.
func TestCommentsQuotedWithWhoAndWhen(t *testing.T) {
	is := forge.Issue{ID: 9, Author: "ann", Body: "## Need\n\nEvery row."}
	early := forge.Note{Author: "bob", Insider: true, Body: "Seen weekly too.", Created: "2026-10-08T06:30:00Z"}
	last := forge.Note{Author: "ann", Insider: true, Body: "Not done: the empty file is left.", Created: "2026-10-09T09:41:00Z"}
	notes := []forge.Note{early, last}
	for _, st := range []*record.State{{}, {AnswerHeld: 2}, {Aside: record.BodyDigest(is.Body)}} {
		got := commented(last, is, st, notes)
		if st.Aside == "" && (!strings.Contains(got, "@bob on 2026-10-08 at 06:30Z:\n> Seen weekly too.") || !strings.Contains(got, "@ann on 2026-10-09 at 09:41Z:\n> Not done")) {
			t.Errorf("the comments not read are not quoted with who and when:\n%s", got)
		}
		if act := actNamed.FindString(strings.ReplaceAll(got, "Your `ready` on it was held", "")); act != "" || strings.Contains(got, "decides") {
			t.Errorf("the task tells the agent what to do with a comment (%s):\n%s", act, got)
		}
	}
}

// The count of the role's Go strings that name an act in backticks goes
// down, never up (#3201): 69 at v1.0.0-rc.3, 60 after #3201. It is
// compared with the count at the merge base with origin/main, never a
// number kept here, so a count lowered stays lowered.
func TestActsNamedInCodeNeverMore(t *testing.T) {
	var paths []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := actsNamed(paths, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	base, err := actsNamedAtBase()
	if err != nil {
		if os.Getenv("GITHUB_ACTIONS") == "true" || os.Getenv("CI") != "" {
			t.Fatalf("no count at the merge base with origin/main to compare with: fetch origin/main whole (fetch-depth: 0): %v", err)
		}
		t.Skipf("no count at the merge base with origin/main to compare with (%d now): %v", n, err)
	}
	t.Logf("%d strings name an act in backticks, %d at the merge base", n, base)
	if n > base {
		t.Errorf("%d strings of the role's code name an act in backticks, more than the %d at the merge base: say the fact, the rule goes in the instruction", n, base)
	}
}

// actsNamedAtBase is actsNamed on this folder as it is at the merge base
// of HEAD with origin/main.
func actsNamedAtBase() (int, error) {
	out, err := exec.Command("git", "merge-base", "HEAD", "origin/main").Output()
	if err != nil {
		return 0, fmt.Errorf("git merge-base: %w", err)
	}
	base := strings.TrimSpace(string(out))
	out, err = exec.Command("git", "ls-tree", "-r", "--name-only", base, ".").Output()
	if err != nil {
		return 0, fmt.Errorf("git ls-tree: %w", err)
	}
	return actsNamed(strings.Fields(string(out)), func(path string) ([]byte, error) {
		return exec.Command("git", "show", base+":./"+path).Output()
	})
}

// actsNamed counts the string literals of the Go files among paths, tests
// left out, that name an act in backticks; read gives a file's text.
func actsNamed(paths []string, read func(string) ([]byte, error)) (int, error) {
	n := 0
	for _, path := range paths {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := read(path)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", path, err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return 0, err
		}
		ast.Inspect(f, func(x ast.Node) bool {
			if l, ok := x.(*ast.BasicLit); ok && l.Kind == token.STRING && actNamed.MatchString(l.Value) {
				n++
			}
			return true
		})
	}
	return n, nil
}
