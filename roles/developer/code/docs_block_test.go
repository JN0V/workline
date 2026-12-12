package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/docmark"
)

const docsHead = "5e59697bbc77f80b91c6ed9a1423d908ad71e49d"

// docsForge is a forge whose check `workline findings` on docsHead holds
// these annotations.
func docsForge(t *testing.T, notes ...forge.Annotation) *forge.Fake {
	t.Helper()
	data, err := json.Marshal(forge.FakeState{Checks: []forge.FakeCheck{
		{Commit: docsHead, Name: forge.GatesCheck, Annotations: []forge.Annotation{{Path: "lib.sh", Line: 2, Level: "failure", Title: "lint", Message: docmark.TakenOver}}},
		{Commit: docsHead, Name: forge.FindingsCheck, Conclusion: "neutral", Annotations: notes},
	}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &forge.Fake{Path: path}
}

// The documentalist's block on a page taken over its budget is asked at
// its head (#2248), each once; a page over on the base only warns, and
// what another check says is not the documentalist's.
func TestDocsAskedReadsTheBlock(t *testing.T) {
	over := "5 lines; the budget is 4: split whole parts into linked pages; " + docmark.TakenOver
	f := docsForge(t,
		forge.Annotation{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: over},
		forge.Annotation{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: over},
		forge.Annotation{Path: "README.md", Line: 3, Level: "failure", Title: "documentalist/section-too-long", Message: "20 words; the budget is 12 per section; " + docmark.TakenOver},
		forge.Annotation{Path: "docs/guide.md", Line: 1, Level: "warning", Title: "documentalist/doc-too-long", Message: "9 lines; the budget is 4: split whole parts into linked pages"},
		forge.Annotation{Path: "docs/old.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: "9 lines; the budget is 4: split whole parts into linked pages"},
	)
	at, asked := docsAsked(f, devmark.Act{GatesAt: docsHead, DocsAt: "4d2d6b1"}, docsHead)
	if at != docsHead {
		t.Errorf("read at %q, want %s", at, docsHead)
	}
	if len(asked) != 2 {
		t.Fatalf("asked %d, want 2 (the page and its section taken over, each once): %+v", len(asked), asked)
	}
	if a := asked[0]; a.Key != "docs|README.md|documentalist/doc-too-long" || a.Where != "README.md" || a.Holds != docsHolds || a.Text != over {
		t.Errorf("the page's block read as %+v", a)
	}
	if a := asked[1]; a.Where != "README.md:3" {
		t.Errorf("the section's block read as %+v", a)
	}
	if l := docsLine(asked[0]); l != "the documentalist's block `README.md`: "+over {
		t.Errorf("its line: %q", l)
	}
}

// A page already over its budget on the base, made longer, asks nothing:
// no annotation says it taken over.
func TestDocsAskedNotTheDebt(t *testing.T) {
	f := docsForge(t, forge.Annotation{Path: "README.md", Line: 1, Level: "warning", Title: "documentalist/doc-too-long", Message: "201 lines; the budget is 200: split whole parts into linked pages"})
	if at, asked := docsAsked(f, devmark.Act{}, docsHead); at != "" || asked != nil {
		t.Errorf("the debt asked at %q: %+v", at, asked)
	}
}

// A block read at a head is not asked again there; at another head, or
// with the head not known, nothing either.
func TestDocsAskedOnceAHead(t *testing.T) {
	f := docsForge(t, forge.Annotation{Path: "README.md", Line: 1, Level: "failure", Title: "documentalist/doc-too-long", Message: "5 lines; " + docmark.TakenOver})
	if at, asked := docsAsked(f, devmark.Act{DocsAt: docsHead[:7]}, docsHead); at != "" || asked != nil {
		t.Errorf("read again at its head: %q %+v", at, asked)
	}
	if at, asked := docsAsked(f, devmark.Act{}, "4d2d6b1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); at != "" || asked != nil {
		t.Errorf("another head's block asked: %q %+v", at, asked)
	}
	if at, asked := docsAsked(f, devmark.Act{}, ""); at != "" || asked != nil {
		t.Errorf("asked with no head: %q %+v", at, asked)
	}
}

// docsAtWritten is the docs-at of the record the intentions l write.
func docsAtWritten(t *testing.T, l []intent.Intention) string {
	t.Helper()
	for _, x := range l {
		v, _ := x.Value.(map[string]any)
		if x.Kind != "comment" || v["sticky"] != devmark.RecordKey {
			continue
		}
		body, _ := v["body"].(string)
		a, ok := devmark.ReadAct(body)
		if !ok {
			t.Fatalf("no record in %q", body)
		}
		return a.DocsAt
	}
	t.Fatal("no record written")
	return ""
}

// A hand-off and a round asking test findings alone keep the head the
// documentalist's block was read at (#2248): the same head's block is not
// asked again after them.
func TestDocsAtKeptPastTheRound(t *testing.T) {
	r := round{MR: 7, Record: devmark.Act{Issue: 2248, Round: 5}, DocsAt: docsHead,
		Asked:    []devmark.Asked{{Key: "docs|README.md|documentalist/doc-too-long", Holds: docsHolds, Where: "README.md", Text: docmark.TakenOver}},
		ToTester: []devmark.Asked{{Key: "t|a_test.go:1", Holds: "warns", Lens: "tests", Where: "a_test.go:1", Text: "a test"}}}
	b := Bounds{Issue: 2248, Draft: 9, Head: docsHead, Frozen: map[string]int{"tests/docs_test.go": 2248}}
	if at := docsAtWritten(t, handOff(r, b, "o/r")); at != docsHead {
		t.Errorf("the hand-off's record: docs-at %q, want %s", at, docsHead)
	}
	if at := docsAtWritten(t, toTesterOnly(r, b, "o/r")); at != docsHead {
		t.Errorf("the test findings' record: docs-at %q, want %s", at, docsHead)
	}
}
