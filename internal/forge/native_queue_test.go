package forge

import (
	"os"
	"path/filepath"
	"testing"
)

// A forge without NativeQueue — the local forge, a command — runs no queue
// of its own; the simulated forge runs one only when its file says so.
func TestNativeQueueNone(t *testing.T) {
	for name, f := range map[string]any{"local": &Local{}, "command": &command{}} {
		if _, ok := f.(NativeQueue); ok {
			t.Errorf("the %s forge says whether a base runs a merge queue: it runs none", name)
		}
	}
	file := filepath.Join(t.TempDir(), "forge.json")
	for _, c := range []struct {
		state string
		want  bool
	}{{`{}`, false}, {`{"merge-queue":true}`, true}} {
		if err := os.WriteFile(file, []byte(c.state), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := (&Fake{Path: file, Repo: t.TempDir()}).NativeQueue("main")
		if err != nil || got != c.want {
			t.Errorf("%s: %v, %v; want %v", c.state, got, err, c.want)
		}
	}
}
