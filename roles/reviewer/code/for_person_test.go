package reviewer

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/contract"
	"github.com/JN0V/workline/internal/kit/verdict"
)

// A finding on a file the author may not change is listed for a person in
// the summary comment, and the hidden record the developer's round reads
// holds it not: no round for it (#2490).
func TestFindingForAPersonIsInTheCommentNotTheRound(t *testing.T) {
	repo, st := boundsFixture(t)
	s := Settings{AIFindings: Gate{All: "block"}}
	f := verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")
	v, _, err := settled(t.TempDir(), repo, s, st, candidates{Related: []Finding{f}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.ForPerson) != 1 || len(v.Change) != 0 {
		t.Fatalf("for a person: %+v, on the change: %+v; want the finding for a person alone", v.ForPerson, v.Change)
	}
	body := summaryComment(v, 0, nil, nil)
	if !strings.Contains(body, "**For a person**") || !strings.Contains(body, "CODEOWNERS") {
		t.Errorf("the comment lists no finding for a person:\n%s", body)
	}
	record := findingsRecord(v, nil, nil)
	if strings.Contains(record, "policy.md") {
		t.Errorf("the developer's round reads the finding for a person: %s", record)
	}
	if !strings.Contains(v.Summary, "beyond the author's bounds") {
		t.Errorf("summary = %q, want the finding for a person counted", v.Summary)
	}
}

// A block a review before left on a file the author may not change
// stands no more: it goes to a person (#2490).
func TestStandingBlockOnAGuardedFileGoesToAPerson(t *testing.T) {
	repo, st := boundsFixture(t)
	st.Standing = []Block{{Lens: "correctness", At: st.Head, Where: "roles/reviewer/policy.md:4", Title: "The line is wrong",
		Cause: Quote{Path: "roles/reviewer/policy.md", Quote: "Read it twice."}, Side: onHead}}
	v, _, err := settled(t.TempDir(), repo, Settings{AIFindings: Gate{All: "block"}}, st, candidates{Failed: []string{"correctness"}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status == verdict.Block || len(v.Record.Blocks) != 0 {
		t.Errorf("status %s, blocks %+v: want the block on the guarded file gone", v.Status, v.Record.Blocks)
	}
	if len(v.ForPerson) != 1 {
		t.Errorf("for a person: %+v, want the block before", v.ForPerson)
	}
}

// The lenses and the verifier are told the author's bounds: the guarded
// file of the change named, the author's own not.
func TestAuthorsBoundsNameTheGuardedFilesOfTheChange(t *testing.T) {
	repo, st := boundsFixture(t)
	said := authorsBounds(keptFiles(repo, st))
	if !strings.Contains(said, "`roles/reviewer/policy.md`: CODEOWNERS") {
		t.Errorf("the guarded file is not named:\n%s", said)
	}
	if strings.Contains(said, "calc/mean.go") {
		t.Errorf("the author's own file is named as kept from them:\n%s", said)
	}
	if got := authorsBounds(nil); got != "" {
		t.Errorf("no guarded file: %q, want nothing said", got)
	}
}

// Scope limit by design: the lenses and the judge reading the issue are
// told a part its Scope leaves to a person is a decision for a person,
// never the author's to do (#2490).
func TestAPartTheScopeLeavesToAPersonIsADecision(t *testing.T) {
	s := whatFor([]ClosedIssue{{ID: 3, Text: "### Issue #3: grid\n\n## Scope\n\n- the workflow: left to a person\n"}}, "")
	if !strings.Contains(s, "A part its Scope leaves to a person") || !strings.Contains(s, "`decision`, for a person") {
		t.Errorf("the lenses are not told a part left to a person is a person's:\n%s", s)
	}
}

// With the developer linked, as in the workline binary, its own rule
// (contract.Code.Guarded) says what is kept from the author: a file it
// guards as a CI file goes to a person too, one it lets pass blocks.
func TestTheDevelopersGuardedSaysTheBounds(t *testing.T) {
	repo, st := boundsFixture(t)
	r := contract.NewRegistry()
	r.Join("coder", contract.Role{Code: &contract.Code{Guarded: func(string, string) func(string) string {
		return func(p string) string {
			if p == "calc/mean.go" {
				return "gate-file"
			}
			return ""
		}
	}}})
	defer contract.UseForTest(r)()
	s := Settings{AIFindings: Gate{All: "block"}}
	v, _, err := settled(t.TempDir(), repo, s, st, candidates{Related: []Finding{verifiedOn("calc/mean.go", 5, "sum(values) / (len(values) + 1)")}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status == verdict.Block || len(v.ForPerson) != 1 || !strings.Contains(v.ForPerson[0].Where, "calc/mean.go") {
		t.Errorf("status %s, for a person %+v: want the gate file's finding for a person", v.Status, v.ForPerson)
	}
	v, _, err = settled(t.TempDir(), repo, s, st, candidates{Related: []Finding{verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Block {
		t.Errorf("status %s: the developer's rule lets the file pass, want a block", v.Status)
	}
}

// linkedBounds links a developer whose rule guards the policy page as
// CODEOWNERS does, and tells a person's commits from the line's agents'
// as person says, each call it answers recorded in asked.
func linkedBounds(t *testing.T, person func(name string) bool, asked *[]string) {
	t.Helper()
	r := contract.NewRegistry()
	r.Join("coder", contract.Role{Code: &contract.Code{
		Guarded: func(string, string) func(string) string {
			return func(p string) string {
				if p == "roles/reviewer/policy.md" {
					return "steering-file"
				}
				return ""
			}
		},
		ByPerson: func(_, from, head, name string) bool {
			*asked = append(*asked, from+".."+head+" "+name)
			return person(name)
		},
	}})
	t.Cleanup(contract.UseForTest(r))
}

// A person's pull request changing a guarded file: a verified important
// finding on it still blocks, the file theirs to change; only the line's
// agents have it kept from them (#2490).
func TestAPersonsChangeToAGuardedFileStillBlocks(t *testing.T) {
	repo, st := boundsFixture(t)
	var asked []string
	linkedBounds(t, func(string) bool { return true }, &asked)
	f := verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")
	v, _, err := settled(t.TempDir(), repo, Settings{AIFindings: Gate{All: "block"}}, st, candidates{Related: []Finding{f}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != verdict.Block || len(v.ForPerson) != 0 {
		t.Errorf("status %s, for a person %+v: want a person's change blocked", v.Status, v.ForPerson)
	}
	if len(v.Record.Blocks) != 1 || v.Record.Blocks[0].Where != f.Where {
		t.Errorf("blocks recorded: %+v, want the finding at %s", v.Record.Blocks, f.Where)
	}
	if len(asked) == 0 || !strings.HasPrefix(asked[0], st.Base+".."+st.Head+" ") {
		t.Errorf("the developer's rule asked %v, want the change's range %s..%s", asked, st.Base, st.Head)
	}
	if said := authorsBounds(keptFiles(repo, st)); said != "" {
		t.Errorf("a person's change is told bounds:\n%s", said)
	}
}

// The line's agents' pull request changing the same guarded file: the
// finding goes to a person, not a block.
func TestTheAgentsChangeToAGuardedFileGoesToAPerson(t *testing.T) {
	repo, st := boundsFixture(t)
	var asked []string
	linkedBounds(t, func(string) bool { return false }, &asked)
	v, _, err := settled(t.TempDir(), repo, Settings{AIFindings: Gate{All: "block"}}, st,
		candidates{Related: []Finding{verifiedOn("roles/reviewer/policy.md", 4, "Read it twice.")}})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status == verdict.Block || len(v.ForPerson) != 1 {
		t.Errorf("status %s, for a person %+v: want the agents' finding for a person", v.Status, v.ForPerson)
	}
}
