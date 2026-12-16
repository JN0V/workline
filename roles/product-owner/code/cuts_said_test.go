package productowner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// Ids past the share's bound are named: Given a share naming more ids
// than are looked for elsewhere in the file, When its mentions are
// written, Then the ids not looked for are named and counted.
func TestMentionsNameTheIdsPastTheBound(t *testing.T) {
	var lines []string
	for i := 1; i <= mentionsIDs+2; i++ {
		lines = append(lines, fmt.Sprintf("- AB-%d: an item", i))
	}
	lines = append(lines, "| AB-1 | done |")
	said, past := mentions(lines, 1, mentionsIDs+2, 1, mentionsIDs+2)
	if past != 2 || !strings.Contains(said, "2 more ids of these lines not looked for here") || !strings.Contains(said, "AB-42") {
		t.Errorf("past %d, said %q", past, said)
	}
}

// Kinds past the cap are left, to say: Given more issues with no kind
// than the kind act's cap, When the light read is planned, Then those
// past it are returned apart.
func TestLightKindsLeavesThePastApart(t *testing.T) {
	var cands []forge.Issue
	for i := 1; i <= 4; i++ {
		cands = append(cands, forge.Issue{ID: i, Title: "t"})
	}
	light, left := lightKinds(cands, nil, record.Act, 3, false)
	if len(light) != 3 || len(left) != 1 {
		t.Errorf("light %d, left %d: want 3 and 1", len(light), len(left))
	}
}
