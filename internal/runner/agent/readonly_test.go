package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/role"
)

// TestReadOnlyNeverAWorktree: a read-only call (the tester's second
// reader, #2326) gets claude's read tools in its read tree, never a
// worktree's edit and shell, even where its run holds a worktree; with
// no read tree, no tool at all.
func TestReadOnlyNeverAWorktree(t *testing.T) {
	bin, dump := t.TempDir(), filepath.Join(t.TempDir(), "args")
	fake := "#!/bin/sh\n{ pwd; for a in \"$@\"; do echo \"[$a]\"; done; } > \"$WORKLINE_ARGS_DUMP\"\ncat > /dev/null\n" +
		"echo '{\"type\":\"result\",\"num_turns\":1,\"result\":\"- note: NO OBJECTION\",\"modelUsage\":{}}'\n"
	must(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o755))
	for _, tool := range claudeShellTools {
		must(t, os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"), 0o755))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WORKLINE_ARGS_DUMP", dump)
	run := func(read bool) string {
		dir, runDir := t.TempDir(), t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, "reader.md"), []byte("Read."), 0o644))
		for _, d := range []string{"in", "out", WorktreeDir} {
			must(t, os.MkdirAll(filepath.Join(runDir, d), 0o755))
		}
		if read {
			must(t, os.MkdirAll(filepath.Join(runDir, ReadTreeDir), 0o755))
		}
		must(t, os.WriteFile(filepath.Join(runDir, "in", "task.md"), []byte("The tests."), 0o644))
		_, err := claude{}.Propose(Request{RunDir: runDir, Repo: t.TempDir(), ReadOnly: true,
			Role: &role.Role{Name: "tester", Dir: dir, InstructionFacet: "reader.md", Intentions: []string{"note"}}})
		if err != nil {
			t.Fatalf("a read-only call failed: %v", err)
		}
		args, _ := os.ReadFile(dump)
		return string(args)
	}
	args := run(true)
	for _, want := range []string{"/" + ReadTreeDir + "\n", "[--tools]\n[" + claudeReadTools + "]", "[--permission-mode]\n[dontAsk]"} {
		if !strings.Contains(args, want) {
			t.Errorf("read-only, its read tree beside a worktree: lacks %q:\n%s", want, args)
		}
	}
	for _, bad := range []string{"/" + WorktreeDir + "\n", "[--allowedTools]", "Bash", "Edit"} {
		if strings.Contains(args, bad) {
			t.Errorf("read-only, its read tree beside a worktree: holds %q:\n%s", bad, args)
		}
	}
	if args := run(false); !strings.Contains(args, "[--tools]\n[]\n") || strings.Contains(args, "/"+WorktreeDir+"\n") {
		t.Errorf("read-only, no read tree: want no tool, never the worktree:\n%s", args)
	}
}
