package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// A session kept to be resumed at the turn cap is removed after the
// call, its transcript and its folder; another session, and an id that
// could reach out of the projects' folder, are left alone.
func TestRemoveSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	p := filepath.Join(dir, "projects", "-tmp-run-readtree")
	for _, err := range []error{
		os.MkdirAll(filepath.Join(p, "s-1"), 0o755),
		os.WriteFile(filepath.Join(p, "s-1.jsonl"), []byte("{}"), 0o644),
		os.WriteFile(filepath.Join(p, "s-2.jsonl"), []byte("{}"), 0o644),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	removeSession("s-1")
	removeSession("../x")
	if _, err := os.Stat(filepath.Join(p, "s-1.jsonl")); !os.IsNotExist(err) {
		t.Error("the session's transcript is left")
	}
	if _, err := os.Stat(filepath.Join(p, "s-1")); !os.IsNotExist(err) {
		t.Error("the session's folder is left")
	}
	if _, err := os.Stat(filepath.Join(p, "s-2.jsonl")); err != nil {
		t.Error("another session is removed")
	}
}
