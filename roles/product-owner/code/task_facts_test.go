package productowner

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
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

// actsNamedMax is how many strings of the role's Go code name an act in
// backticks: 69 at v1.0.0-rc.3 (#3201). The rule is the instruction's; a
// string added here that names one raises the count, and fails.
const actsNamedMax = 60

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
// down, never up (#3201).
func TestActsNamedInCodeNeverMore(t *testing.T) {
	n := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(x ast.Node) bool {
			if l, ok := x.(*ast.BasicLit); ok && l.Kind == token.STRING && actNamed.MatchString(l.Value) {
				n++
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n > actsNamedMax {
		t.Errorf("%d strings of the role's code name an act in backticks, more than %d: say the fact, the rule goes in the instruction", n, actsNamedMax)
	}
}
