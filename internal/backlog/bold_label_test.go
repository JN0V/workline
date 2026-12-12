package backlog

import (
	"strings"
	"testing"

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
	ins := insert("**Need:** a need.\n\n**Validation**\n- **A:** Given a, When b, Then c.", "scope", "`x.go`")
	if !strings.Contains(ins, "## Scope\n\n`x.go`") {
		t.Fatalf("insert: %q", ins)
	}
}
