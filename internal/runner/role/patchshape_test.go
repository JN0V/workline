package role

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// patch-shape is one the output contract can show: a diff or a file
// whole; any other word is refused when the role loads.
func TestPatchShapeKnownOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "r"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(shape string) {
		if err := os.WriteFile(filepath.Join(dir, "r", "role.yaml"), []byte("contract: 1\nname: r\nintentions: [patch]\npatch-shape: "+shape+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{PatchDiff, PatchWhole} {
		write(s)
		if r, err := Load(dir, "r"); err != nil || r.PatchShape != s {
			t.Errorf("patch-shape %s: %v, %v", s, r, err)
		}
	}
	write("hunks")
	if _, err := Load(dir, "r"); err == nil || !strings.Contains(err.Error(), `patch-shape "hunks"`) {
		t.Errorf("patch-shape hunks: %v, want it refused", err)
	}
}
