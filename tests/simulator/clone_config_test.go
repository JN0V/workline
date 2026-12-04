package simulator

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// throwawayClone is a git repository of its own holding a copy of this
// module, as it is in the working tree now, one commit on main, its
// core.bare false and no remote. The simulator runs from it, or from a
// linked worktree of it, as it would from a developer's clone; nothing
// of the real repository is touched. It returns the clone's folder.
func throwawayClone(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == ".git" || e.Name() == ".workline-runs" {
			continue
		}
		if out, err := exec.Command("cp", "-a", filepath.Join(root, e.Name()), clone).CombinedOutput(); err != nil {
			t.Fatalf("copying %s: %v\n%s", e.Name(), err, out)
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-q", "--no-verify", "-m", "the project"},
	} {
		throwawayGit(t, clone, args...)
	}
	return clone
}

// withoutGit is the environment with no GIT_ variable of the machine's.
func withoutGit() []string {
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !strings.HasPrefix(name, "GIT_") {
			env = append(env, kv)
		}
	}
	return env
}

func throwawayGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(withoutGit(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// simulatorLeavesConfig runs the simulator's own `go test -count=1` from
// workdir, a shell that holds GIT_DIR as a git hook's does (gitDir), and
// checks that the clone's .git/config is byte for byte what it was. The
// run is TestMain (the fixture repository, the engine's build) and the
// tests that start an engine and the fixture's script; the tests that
// are these ones are left out, or the run would start itself again.
func simulatorLeavesConfig(t *testing.T, clone, workdir, gitDir string) {
	t.Helper()
	config := filepath.Join(clone, ".git", "config")
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-run", "^(TestBackstopStopsRounds|TestSameSourcesOneBuild)$", "./tests/simulator/")
	cmd.Dir = workdir
	cmd.Env = append(withoutGit(), "GIT_DIR="+gitDir, "GOFLAGS="+os.Getenv("GOFLAGS")+" -buildvcs=false")
	out, runErr := cmd.CombinedOutput()
	after, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the clone's .git/config changed by the run\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if runErr != nil {
		tail := string(out)
		if len(tail) > 3000 {
			tail = tail[len(tail)-3000:]
		}
		t.Errorf("go test in %s: %v\n%s", workdir, runErr, tail)
	}
}

// TestWorktreeRunLeavesCloneConfig: Worktree run. Given a linked
// worktree of a clone whose core.bare is false, when the simulator runs
// in it with the worktree's git dir inherited as GIT_DIR, then the
// clone's .git/config is byte for byte the same.
func TestWorktreeRunLeavesCloneConfig(t *testing.T) {
	clone := throwawayClone(t)
	wt := filepath.Join(filepath.Dir(clone), "wt")
	throwawayGit(t, clone, "worktree", "add", "-q", "-b", "linked", wt)
	simulatorLeavesConfig(t, clone, wt, filepath.Join(clone, ".git", "worktrees", filepath.Base(wt)))
}

// TestPlainCloneRunLeavesCloneConfig: Plain clone run. Given a clone,
// when the simulator runs in it with its git dir inherited as GIT_DIR,
// then its .git/config is byte for byte the same.
func TestPlainCloneRunLeavesCloneConfig(t *testing.T) {
	clone := throwawayClone(t)
	simulatorLeavesConfig(t, clone, clone, filepath.Join(clone, ".git"))
}
