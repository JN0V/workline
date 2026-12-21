package acts

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// boldIssue is a person's issue written with bold labels (workline #2317).
const boldIssue = "**Need:** a project's owner needs the documentalist to find the false claims a search shows.\n\n" +
	"**Validation**\n" +
	"- **Scenario: a claim only a search disproves**\n  Given a page claiming a feature, When it runs, Then the claim is fixed.\n\n" +
	"**Scope**\n- `roles/documentalist/code/read.go`\n"

// Given an issue whose sections are bold labels, When the product owner
// refines it, Then nothing is said missing and no section is written twice.
func TestBoldLabelsNotWrittenTwice(t *testing.T) {
	is := forge.Issue{ID: 1, Body: boldIssue, Author: "ann", Insider: true}
	if m := record.Missing(is, nil); len(m) > 0 {
		t.Fatalf("said missing: %v", m)
	}
	if left := record.NotReady(is, nil, true); len(left) > 0 {
		t.Fatalf("not ready: %v", left)
	}
	body, added, kept := Refine(boldIssue, record.Proposal{Do: "refine", Issue: 1, Validation: "- **Again:** Given a, When b, Then c.", Scope: "`x.go`"}, record.Keeper)
	if len(added) > 0 || len(kept) != 2 {
		t.Fatalf("added %v, kept %v", added, kept)
	}
	for _, h := range []string{"Validation", "Scope"} {
		if n := strings.Count(body, h); n != 1 {
			t.Errorf("%s written %d times:\n%s", h, n, body)
		}
	}
}

// Given a bold label's section rewritten, When the role fills it, Then its
// line becomes a heading and the old text on it is gone.
func TestBoldLabelFilledAsHeading(t *testing.T) {
	body := fill("**Scope:** old guess\n\n**Validation**\n- **A:** Given a, When b, Then c.", "Scope", "`new.go`")
	if strings.Contains(body, "old guess") || !strings.HasPrefix(body, "## Scope\n\n`new.go`") {
		t.Fatalf("fill: %q", body)
	}
	if got := worktext.Sections(body); got["Scope"] != "\n`new.go`\n\n" || got["Validation"] != "- **A:** Given a, When b, Then c.\n" {
		t.Errorf("fill read back: %q", got)
	}
	ins := insert("**Need:** a need.\n\n**Validation**\n- **A:** Given a, When b, Then c.", "scope", "`x.go`")
	if !strings.Contains(ins, "## Scope\n\n`x.go`") {
		t.Fatalf("insert: %q", ins)
	}
	if got := worktext.Sections(ins); got["Validation"] != "- **A:** Given a, When b, Then c.\n\n" || got["Scope"] != "\n`x.go`\n" {
		t.Errorf("insert read back: %q", got)
	}
}

// Given a person's bold-label Validation below a Scope the role rewrote as
// "## Scope", When the role rewrites the Scope again, Then their Validation
// is still read, and kept.
func TestBoldLabelKeptBelowARewrittenHeading(t *testing.T) {
	in := "**Need:** a need.\n\n**Scope:** old guess\n\n**Validation:** Given a, When b, Then c."
	body, _, _ := Refine(in, record.Proposal{Scope: "`new.go`", Revise: []string{"Scope"}}, record.Keeper)
	if got := worktext.Sections(body); got["Validation"] != "Given a, When b, Then c.\n" {
		t.Fatalf("after one rewrite: Sections = %q\n%s", got, body)
	}
	body, _, _ = Refine(body, record.Proposal{Scope: "`newer.go`", Revise: []string{"Scope"}}, record.Keeper)
	if !strings.Contains(body, "**Validation:** Given a, When b, Then c.") || !strings.Contains(body, "`newer.go`") || strings.Contains(body, "`new.go`") {
		t.Errorf("after two rewrites: %q", body)
	}
}

// Given a person's bold-label Scope, When the role inserts a "## " section
// above it, Then their Scope is still read: never said missing, written a
// second time, nor deleted by a rewrite of the section above it.
func TestBoldLabelKeptBelowAnInsertedHeading(t *testing.T) {
	in := "**Need:** a need.\n\n**Scope:** `x.go`"
	body, _, _ := Refine(in, record.Proposal{Validation: "- **A:** Given a, When b, Then c."}, record.Keeper)
	if m := record.Missing(forge.Issue{Body: body}, nil); len(m) > 0 {
		t.Fatalf("said missing: %v\n%s", m, body)
	}
	again, _, _ := Refine(body, record.Proposal{Scope: "`role.go`"}, record.Keeper)
	if n := strings.Count(again, "Scope"); n != 1 || !strings.Contains(again, "**Scope:** `x.go`") {
		t.Errorf("Scope written %d times: %q", n, again)
	}
	revised, _, _ := Refine(body, record.Proposal{Validation: "- **B:** Given d, When e, Then f.", Revise: []string{"Validation"}}, record.Keeper)
	if !strings.Contains(revised, "**Scope:** `x.go`") || !strings.Contains(revised, "**B:**") {
		t.Errorf("Validation rewritten: %q", revised)
	}
}
