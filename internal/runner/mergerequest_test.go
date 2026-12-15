package runner

import (
	"os"
	"path/filepath"
	"testing"
)

// out/merge-request.yaml is read once; a key whose value is not of its
// type holds only the readers of that key, a key given twice every one.
func TestMergeRequestFileHoldsEachReaderByItsOwnKeys(t *testing.T) {
	write := func(text string) string {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "out", "merge-request.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	dir := write("key: Task A\npush: fix it\nready: maybe\nunopened: [x]\nrecord: {sticky: s, body: [1]}\n")
	if got := ownPush(dir); got != "fix it" {
		t.Errorf("push = %q, want it read beside a ready and an unopened not of their types", got)
	}
	if ownReady(dir) {
		t.Error("ready: maybe read as true")
	}
	if _, err := unopened(dir); err == nil {
		t.Error("unopened: [x] read with no error")
	}
	if k, b := openedRecord(dir); k != "" || b != "" {
		t.Errorf("record = %q, %q: a record half read is none", k, b)
	}
	if got := proposedTask(dir); got != "task-a" {
		t.Errorf("task = %q, want task-a", got)
	}
	dir = write("push: a\npush: b\n")
	if _, err := unopened(dir); ownPush(dir) != "" || err == nil {
		t.Error("a key given twice read")
	}
	if _, found := readMergeRequest(t.TempDir()); found {
		t.Error("no file found")
	}
}
