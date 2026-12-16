package documentalist

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

const tokensDoc = "# A\n\nSee [the overview](overview.md).\n\nTokens are never written to disk.\n"

// Cut said nowhere: Given a doc linking to a page that shares a line's
// words but says the opposite, When a patch deletes that line with no
// claim, Then it is refused as `rewritten`: a cut is found as a passage.
func TestCutOfWordsNotSaidRefused(t *testing.T) {
	repo := readerRepo(t, map[string]string{
		"docs/a.md":        tokensDoc,
		"docs/overview.md": "# Overview\n\nTokens are written to disk, then read when a session starts.\n",
	})
	diff := "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -3,3 +3,1 @@\n See [the overview](overview.md).\n-\n-Tokens are never written to disk.\n"
	c := &splitTask{Doc: "docs/a.md", Keys: []string{"doc-too-long docs/a.md"}}
	found, err := judgeSplit(repo, readerSettings(), c, patchOf(diff), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !refusedAs(found, "rewritten", "Tokens are never written to disk.") {
		t.Fatalf("want the line refused as rewritten, got %+v", found)
	}
}

// Cut said where the pointer leads: Given a page saying a line as written,
// When a patch puts a pointer to it in the line's place, Then the cut
// passes; with no pointer written, the doc's older link to that page is not
// where the line is said, and it is refused.
func TestCutSaidWhereThePointerLeads(t *testing.T) {
	files := map[string]string{
		"docs/a.md":        tokensDoc,
		"docs/overview.md": "# Overview\n\nTokens are never written to disk, and a session keeps them in memory.\n",
	}
	c := &splitTask{Doc: "docs/a.md", Keys: []string{"doc-too-long docs/a.md"}}
	cut := "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -5 +5 @@\n-Tokens are never written to disk.\n+Where tokens live is in [the overview](overview.md#overview).\n"
	found, err := judgeSplit(readerRepo(t, files), readerSettings(), c, patchOf(cut), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("a cut said where its pointer leads must pass, got %s %s: %s", f.Rule, f.Where, f.Message)
	}
	bare := "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -3,3 +3,1 @@\n See [the overview](overview.md).\n-\n-Tokens are never written to disk.\n"
	found, err = judgeSplit(readerRepo(t, files), readerSettings(), c, patchOf(bare), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !refusedAs(found, "rewritten", "Tokens are never written to disk.") {
		t.Fatalf("want a cut with no pointer refused as rewritten, got %+v", found)
	}
}

// refusedAs says whether found holds a refusal of that rule whose message
// holds the words.
func refusedAs(found []verdict.Finding, rule, words string) bool {
	for _, f := range found {
		if f.Rule == rule && strings.Contains(f.Message, words) {
			return true
		}
	}
	return false
}
