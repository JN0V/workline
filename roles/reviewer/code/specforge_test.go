package reviewer

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// A review not whole keeps the last record's round and findings open, so
// partial findings never reset the rounds (#128).
func TestSpecRecordNotWholeKeepsTheRounds(t *testing.T) {
	prior := &record.SpecReview{Body: "aaaaaaaaaaaa", Round: 3, Open: 2, In: []string{"Scope"}}
	st := state{Spec: &Spec{Path: "#4", Text: "## Scope\n\nx", Digest: "bbbbbbbbbbbb", Round: 4, Prior: prior}}
	r := specRecord(st, Review{Complete: false})
	if r.Body != "" || r.Round != 3 || r.Open != 2 || len(r.In) != 1 {
		t.Fatalf("record %+v, want round 3, 2 open, no body", r)
	}
	if r := specRecord(st, Review{Complete: true}); r.Body != "bbbbbbbbbbbb" || r.Round != 4 || r.Open != 0 {
		t.Fatalf("whole review recorded %+v", r)
	}
}

// On an issue a person wrote whole, a finding in their Validation is
// theirs to answer; one in their Verification the tester's, answered as
// it writes the tests (ADR-0066): the comment says each.
func TestSpecCommentPersonsSectionIsTheirs(t *testing.T) {
	body := "## Need\n\nA.\n\n## Verification\n\nThe mean works well.\n\n## Validation\n\nC.\n\n## Scope\n\ncalc/calc.go\n"
	mine := revisable(forge.Issue{ID: 4, Body: body}, &record.State{})
	if !slices.Equal(mine, []string{"Scope"}) {
		t.Fatalf("a person's issue: the product owner's sections %v, want Scope", mine)
	}
	c := specComment(Review{Summary: "2 findings"}, record.SpecReview{Body: "b", Round: 1, Open: 2, In: []string{"Validation", "Verification"}}, 5, mine)
	for _, want := range []string{"**Holds it from ready**", "Verification, the tester's: it answers it as it writes the tests", "Validation, a person's: the product owner never rewrites it and asks its reporter", "accepts the issue as it reads with `workline:accepted`"} {
		if !strings.Contains(c, want) {
			t.Errorf("comment lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "Verification, a person's") || strings.Contains(c, "Verification, the product owner's") {
		t.Errorf("comment leaves the Verification to another than the tester:\n%s", c)
	}
}

// A finding in a Verification the product owner wrote, as it wrote it
// before ADR-0066, is the tester's now: it holds nothing from ready.
func TestSpecCommentOwnersSectionIsRewritten(t *testing.T) {
	verification := "\nThe mean works well.\n\n"
	body := "## Need\n\nA.\n\n## Verification\n" + verification + "## Validation\n\nC.\n\n## Scope\n\ncalc/calc.go\n"
	st := &record.State{}
	st.SetWrote("Verification", record.BodyDigest(verification))
	mine := revisable(forge.Issue{ID: 4, Body: body}, st)
	if !slices.Equal(mine, []string{"Scope"}) {
		t.Fatalf("the product owner's sections %v, want Scope", mine)
	}
	c := specComment(Review{Summary: "1 finding"}, record.SpecReview{Body: "b", Round: 1, Open: 1, In: []string{"Verification"}}, 5, mine)
	for _, want := range []string{"**Holds nothing**", "Verification, the tester's: it answers it as it writes the tests"} {
		if !strings.Contains(c, want) {
			t.Errorf("comment lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "a person's") || strings.Contains(c, "Holds it from ready") {
		t.Errorf("comment holds it, or says a person answers the tester's section:\n%s", c)
	}
}

// A section the table gives no meaning, its text on top the product
// owner's: the section is a person's, never matched to the text on top
// by their both having no meaning (#3031).
func TestWhoAnswersAnUnknownSectionIsTheirs(t *testing.T) {
	got := whoAnswers([]string{"Context"}, []string{record.SpecTop})
	if !strings.HasPrefix(got, "Context, a person's:") {
		t.Errorf("an unknown section: %q, want a person's", got)
	}
}

// A heading opening on a letter of more than one byte is said whole, as
// the person wrote it: only the engine's words open on a capital.
func TestWhoAnswersKeepsAHeadingAsWritten(t *testing.T) {
	for _, h := range []string{"🎯 Goal", "Étapes", "étapes"} {
		got := whoAnswers([]string{h}, nil)
		if !utf8.ValidString(got) || !strings.HasPrefix(got, h+", a person's:") {
			t.Errorf("%q: %q, want it said as written", h, got)
		}
	}
	if got := whoAnswers([]string{record.SpecTop}, []string{record.SpecTop}); !strings.HasPrefix(got, "Its text on top, the product owner's:") {
		t.Errorf("the text on top: %q", got)
	}
}
