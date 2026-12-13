package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// A capped read call killed before it said its session (review of the
// lot A-C, finding 6): Given a reading agent with a turn cap, its session
// kept to be resumed, When it dies with no result message, so its
// session id is never read, Then its transcript is removed all the same,
// and another project's left alone.
func TestCappedReadCallLeavesNoSession(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	other := filepath.Join(config, "projects", "-home-someone-work")
	must(t, os.MkdirAll(other, 0o755))
	must(t, os.WriteFile(filepath.Join(other, "s-0.jsonl"), []byte("{}"), 0o644))
	bin := t.TempDir()
	script := "#!/bin/sh\ncat > /dev/null\n" +
		"p=\"$CLAUDE_CONFIG_DIR/projects/$(pwd -P | sed 's/[^A-Za-z0-9]/-/g')\"\n" +
		"mkdir -p \"$p\" && echo '{}' > \"$p/s-9.jsonl\"\necho 'killed' >&2\nexit 1\n"
	must(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir, runDir := t.TempDir(), t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "instruction.md"), []byte("Read."), 0o644))
	for _, d := range []string{"in", "out", ReadTreeDir} {
		must(t, os.MkdirAll(filepath.Join(runDir, d), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte("The issue."), 0o644))
	if _, err := (claude{}).Propose(Request{RunDir: runDir, Repo: t.TempDir(), MaxTurns: 40,
		Role: &role.Role{Name: "tester", Dir: dir, Intentions: []string{"patch", "covers"}}}); err == nil {
		t.Fatal("a call that died was read as an answer")
	}
	left, _ := filepath.Glob(filepath.Join(config, "projects", "*", "s-9.jsonl"))
	if len(left) > 0 {
		t.Errorf("the dead call's session is left on disk: %v", left)
	}
	if _, err := os.Stat(filepath.Join(other, "s-0.jsonl")); err != nil {
		t.Errorf("another project's session removed: %v", err)
	}
}
