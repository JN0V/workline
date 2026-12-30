package auditor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// A true defect whose title an open issue on another subject has is said
// not opened, never held by that issue, which is left as it is (#3338).
func TestDefectOfAnOpenIssuesTitleIsSaidNotOpened(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n\nconst Limit = 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "a.go"}, {"-c", "core.hooksPath=/dev/null", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "feat: add a"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [{"id": 7, "title": "The limit is zero", "body": "About b.go.", "labels": ["workline:ready"], "comments": []}], "merge-requests": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	d := &Defect{Path: "a.go", Quote: "const Limit = 0", Lens: "correctness", Title: "The limit is zero"}
	if err := openDefects(&Result{Week: "2026-W02", Drawn: []Act{{Defect: d}}}, repo, f); err != nil {
		t.Fatal(err)
	}
	if d.Issue != 0 || !strings.HasPrefix(d.Said, "not opened: #7, open, already has the title") {
		t.Errorf("held by #%d, said %q", d.Issue, d.Said)
	}
	is, err := f.Issue(7)
	comments, _ := f.Comments(forge.Target{Kind: "issue", ID: 7})
	if err != nil || len(comments) != 0 || len(is.Labels) != 1 || is.Labels[0] != "workline:ready" {
		t.Errorf("the issue: labels %v, %d comments, %v", is.Labels, len(comments), err)
	}
}
