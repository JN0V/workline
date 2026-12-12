package states

import (
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// stateOfRead is the product owner's state comment of an issue it read
// on its body as it is: nothing drafted, nothing asked.
func stateOfRead(is forge.Issue) []forge.Note {
	state := "```yaml\nsources: []\nconfirmed: d8c4dff\nbody: " + record.BodyDigest(is.Body) + "\n```\n\n" + record.StateMarker(record.Keeper)
	return []forge.Note{{Body: state}}
}

const (
	validationSection = "## Validation\n\n- **Three rows:** Given three sales, When I export the day, Then the file holds three rows.\n\n"
	scopeSection      = "## Scope\n\nsrc/export/csv.go"
)

// Text on top is the Need.
// Given an issue written by a person whose text on top states a need, and
// no Need section, When the product owner reads it and drafts nothing,
// Then the issue is not said to lack a Need, and it is not blocked for it.
func TestUnrefinedAPersonsTextOnTopIsItsNeed(t *testing.T) {
	is := forge.Issue{ID: 9, Title: "Rows lost", Author: "ann", Insider: true, Labels: []string{"workline:to-refine"},
		Body: "Exports lose their last row: a user exporting 3 sales gets 2 rows.\n\n" + validationSection + scopeSection}
	if lacks, _ := unrefined(is, stateOfRead(is)); lacks != "" {
		t.Fatalf("an issue with its Need on top is said to lack %q, want nothing", lacks)
	}
}

// Plain label too.
// Given an issue opening `Need: a maintainer …` with no bold and no
// heading, When the line reads it, Then it counts as having a Need.
func TestUnrefinedAPlainNeedLabelCountsAsANeed(t *testing.T) {
	is := forge.Issue{ID: 10, Title: "Keep the last row", Author: "ann", Insider: true, Labels: []string{"workline:to-refine"},
		Body: "Need: a maintainer wants every export to keep its last row.\n\n" + validationSection + scopeSection}
	if lacks, _ := unrefined(is, stateOfRead(is)); lacks != "" {
		t.Fatalf("an issue opening `Need:` is said to lack %q, want nothing", lacks)
	}
}

// A role's text on top still lacks.
// Given an issue whose text on top a role wrote, and no Need section, When
// the product owner drafts nothing, Then it is said to lack a Need, as
// today.
func TestUnrefinedARolesTextOnTopStillLacksANeed(t *testing.T) {
	body := "The loop ends early.\n\nOpened by the reviewer role.\n\n<!-- workline:opened-by=reviewer -->"
	is := forge.Issue{ID: 11, Title: "Loop ends early", Author: "workline-app[bot]", Labels: []string{"workline:to-refine"}, Body: body}
	if lacks, _ := unrefined(is, stateOfRead(is)); lacks != "Need, Validation, Scope" {
		t.Fatalf("a role's issue is said to lack %q, want %q", lacks, "Need, Validation, Scope")
	}
}

// Other sections still count.
// Given a person's text on top and no Validation, When the product owner
// drafts nothing, Then the issue is said to lack a Validation only.
func TestUnrefinedOtherSectionsStillCount(t *testing.T) {
	is := forge.Issue{ID: 12, Title: "Rows lost", Author: "ann", Insider: true, Labels: []string{"workline:to-refine"},
		Body: "Exports lose their last row: a user exporting 3 sales gets 2 rows.\n\n" + scopeSection}
	if lacks, _ := unrefined(is, stateOfRead(is)); lacks != "Validation" {
		t.Fatalf("an issue with no Validation is said to lack %q, want %q", lacks, "Validation")
	}
}
