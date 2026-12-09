package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Personal config invalid
// Given ~/.config/workline/config.yaml does not parse,
// When a command reads the person's settings, twice,
// Then the file and its error are said on stderr, once.
func TestPersonalConfigInvalidIsSaid(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "workline", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("ai: claude\napprove-push: [not, a, bool]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	userConfigInvalid = sync.Once{}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	read := make(chan []byte)
	go func() { out, _ := io.ReadAll(r); read <- out }()
	old := os.Stderr
	os.Stderr = w
	first, second := userConfig(), userConfig()
	os.Stderr = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	said := string(<-read)

	if n := strings.Count(said, path); n != 1 {
		t.Errorf("stderr names %s %d times, want once: %q", path, n, said)
	}
	if first.AI != "claude" || second.AI != "claude" {
		t.Errorf("the settings that parsed are lost: %+v, %+v", first, second)
	}
	if first.approvePush() {
		t.Errorf("a push approval that did not parse is on: %+v", first)
	}
}
