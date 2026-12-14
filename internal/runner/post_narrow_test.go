package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/runner/role"
)

// post narrowing away every patch of a valid set leaves the claims that
// cited why they took words out citing nothing: they go with the patches,
// and what is left is applied; never an engine error that blocks the line
// (#2934's documentalist, its fix refused and its record kept in a comment).
func TestNarrowedByPostDropsClaimsLeftWithoutPatch(t *testing.T) {
	r := &role.Role{Name: "documentalist", Intentions: []string{"patch", "claim", "note", "comment"}}
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	claim := intent.Intention{Kind: "claim", Value: map[string]any{
		"doc": "docs/moves.md", "lines": "38", "status": "contradicted",
		"source": map[string]any{"path": "tests/cases/a.yaml", "quote": "red: x"}, "why": "the list is gone",
	}}
	note := intent.Intention{Kind: "note", Value: map[string]any{"doc": "docs/moves.md", "text": "left line 46"}}
	comment := intent.Intention{Kind: "comment", Value: map[string]any{"body": "Docs judged, nothing pushed", "sticky": "judged"}}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{claim, claim, note, comment}); err != nil {
		t.Fatal(err)
	}
	got, err := narrowedByPost(r, Options{Repo: t.TempDir()}, runDir, nil, nil)
	if err != nil {
		t.Fatalf("post's narrowing of a valid set was taken for an invalid one: %v", err)
	}
	var kinds []string
	for _, i := range got {
		kinds = append(kinds, i.Kind)
	}
	if len(got) != 2 || got[0].Kind != "note" || got[1].Kind != "comment" {
		t.Errorf("narrowed = %v, want the note and the comment, the claims dropped", kinds)
	}
	written, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != len(got) {
		t.Errorf("out/intentions.yaml holds %d proposals, the run applies %d", len(written), len(got))
	}

	// Claims all post left: nothing is applied, and out/intentions.yaml
	// says none, not the claims dropped.
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{claim, claim}); err != nil {
		t.Fatal(err)
	}
	got, err = narrowedByPost(r, Options{Repo: t.TempDir()}, runDir, nil, nil)
	if err != nil {
		t.Fatalf("post's narrowing to claims alone was taken for an invalid set: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("narrowed = %d proposals, want none", len(got))
	}
	if written, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml")); err != nil || len(written) != 0 {
		t.Errorf("out/intentions.yaml holds %d proposals (%v), want none", len(written), err)
	}

	// Beside a patch post kept, a claim stays: it cites why that patch
	// takes words out.
	patch := intent.Intention{Kind: "patch", Value: "--- a/docs/moves.md\n+++ b/docs/moves.md\n@@ -1 +1 @@\n-a\n+b\n"}
	r.Duties.Writes = []string{"docs/**"}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{patch, claim, note}); err != nil {
		t.Fatal(err)
	}
	got, err = narrowedByPost(r, Options{Repo: t.TempDir()}, runDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Errorf("narrowed = %d proposals, want the patch, its claim and the note", len(got))
	}

	// A claim is still refused where the role may make none: post cannot
	// add a kind the role does not allow.
	r.Intentions = []string{"patch", "note", "comment"}
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{patch, claim}); err != nil {
		t.Fatal(err)
	}
	if _, err := narrowedByPost(r, Options{Repo: t.TempDir()}, runDir, nil, nil); err == nil {
		t.Error("a claim from a role that makes none passed")
	}
}
