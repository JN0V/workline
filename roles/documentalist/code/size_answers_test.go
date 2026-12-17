package documentalist

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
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
	found, _, _, err := judgeSplit(repo, readerSettings(), c, patchOf(diff), nil)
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
	found, _, _, err := judgeSplit(readerRepo(t, files), readerSettings(), c, patchOf(cut), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("a cut said where its pointer leads must pass, got %s %s: %s", f.Rule, f.Where, f.Message)
	}
	bare := "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -3,3 +3,1 @@\n See [the overview](overview.md).\n-\n-Tokens are never written to disk.\n"
	found, _, _, err = judgeSplit(readerRepo(t, files), readerSettings(), c, patchOf(bare), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !refusedAs(found, "rewritten", "Tokens are never written to disk.") {
		t.Fatalf("want a cut with no pointer refused as rewritten, got %+v", found)
	}
}

// Cut of a line negated: Given a page the pointer leads to saying a long
// line but for one word, "not", When a patch cuts that line, Then it is
// refused as `rewritten`: a line is said with all its words in a row. A
// line said on the page with its link's target changed, its words the same,
// passes.
func TestCutOfANegatedLineRefused(t *testing.T) {
	const line = "The cache is flushed to disk when the server stops, so a restart keeps every session a user had open."
	c := &splitTask{Doc: "docs/a.md", Keys: []string{"doc-too-long docs/a.md"}}
	cut := "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -3 +3 @@\n-" + line + "\n+How the cache behaves is in [the overview](overview.md).\n"
	repo := readerRepo(t, map[string]string{
		"docs/a.md":        "# A\n\n" + line + "\n",
		"docs/overview.md": "# Overview\n\n" + strings.Replace(line, "is flushed", "is not flushed", 1) + "\n",
	})
	found, _, _, err := judgeSplit(repo, readerSettings(), c, patchOf(cut), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !refusedAs(found, "rewritten", "The cache is flushed to disk") {
		t.Fatalf("want the negated line refused as rewritten, got %+v", found)
	}

	const linked = "Sessions are kept as [the API](api.md) says."
	cut = "--- a/docs/a.md\n+++ b/docs/a.md\n@@ -3 +3 @@\n-" + linked + "\n+How sessions are kept is in [the overview](overview.md).\n"
	repo = readerRepo(t, map[string]string{
		"docs/a.md":        "# A\n\n" + linked + "\n",
		"docs/api.md":      "# API\n\nCalls.\n",
		"docs/overview.md": "# Overview\n\nSessions are kept as [the API](api.md#calls) says.\n",
	})
	found, _, _, err = judgeSplit(repo, readerSettings(), c, patchOf(cut), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Errorf("a line said with its link's target changed must pass, got %s %s: %s", f.Rule, f.Where, f.Message)
	}
}

// Unrelated link: Given a doc linking to another page, not to the doc
// weighed, When a patch only repoints that link at the doc weighed, Then
// it is refused: a page joined changes only its links to the doc.
func TestUnrelatedLinkRepointedRefused(t *testing.T) {
	repo := readerRepo(t, map[string]string{
		"docs/a.md":   "# A\n\nOne.\n",
		"docs/api.md": "# API\n\nTwo.\n",
		"docs/b.md":   "# B\n\nSee [the API](api.md).\n",
	})
	diff := "--- a/docs/b.md\n+++ b/docs/b.md\n@@ -3 +3 @@\n-See [the API](api.md).\n+See [the API](a.md).\n"
	c := &splitTask{Doc: "docs/a.md", Keys: []string{"doc-too-long docs/a.md"}}
	found, _, _, err := judgeSplit(repo, readerSettings(), c, patchOf(diff), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !refusedAs(found, "rewritten", "a link to another doc stays as it is") {
		t.Fatalf("want the repointed link refused, got %+v", found)
	}
}

// Notes about the doc: a note naming another doc only is not the reason
// given for this one; a note naming it, by its path's end, or naming none,
// is.
func TestNotesSaidOfTheDocOnly(t *testing.T) {
	intents := []intent.Intention{
		{Kind: "note", Value: map[string]any{"doc": "docs/b.md", "text": "about b"}},
		{Kind: "note", Value: map[string]any{"doc": "a.md", "text": "about a"}},
		{Kind: "note", Value: "about nothing named"},
	}
	if got := notesSaid(intents, nil, "docs/a.md"); got != "about a about nothing named" {
		t.Fatalf("notes said of docs/a.md: %q", got)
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
