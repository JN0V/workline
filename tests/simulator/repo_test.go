package simulator

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/engine"
)

// fixture is the C++ project the traces run on: the trial's Scope paths,
// small, each component's native suites in test/test_*/, built by g++ and
// run by tools/workline-tests.sh, as the trial copy's script ran
// PlatformIO's.
const fixture = "fixture"

// gitEnv is git with no machine's config, a fixed author and date.
var gitEnv = []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
	"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
	"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z"}

// gitLocating are the variables that tell git which repository, index
// or object store to act on, whatever its folder. A shell in a linked
// worktree, a git hook, holds some of them: inherited, they would point
// the simulator's git calls, and its engine's, at the person's clone
// (#2672). None reaches a git call the simulator makes or starts.
var gitLocating = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX"}

// unlocate takes the gitLocating variables out of this process's
// environment: the engine runs in process too, its git calls inherit it.
func unlocate() {
	for _, name := range gitLocating {
		_ = os.Unsetenv(name)
	}
}

// simEnv is this process's environment without the gitLocating
// variables, extra appended: the environment of every command the
// simulator starts.
func simEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !slices.Contains(gitLocating, name) {
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

// engineCmd is the engine's binary run in dir with args, on simEnv.
func engineCmd(dir string, extra []string, args ...string) *exec.Cmd {
	cmd := exec.Command(engine.Self(), args...)
	cmd.Dir, cmd.Env = dir, simEnv(extra...)
	return cmd
}

func gitIn(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, simEnv(gitEnv...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %v: %v\n%s", args, err, out)
	}
	return nil
}

// fixtureRepo makes repo from the fixture and the line's config, one
// commit on main, and its bare remote beside it, origin.git; a copy of
// both names its own (newWorld).
func fixtureRepo(repo string) error {
	origin := filepath.Join(filepath.Dir(repo), "origin.git")
	src, err := filepath.Abs(fixture)
	if err != nil {
		return err
	}
	if out, err := exec.Command("cp", "-a", src, repo).CombinedOutput(); err != nil {
		return fmt.Errorf("the fixture: %v\n%s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(config), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", "."},
		{"add", "."},
		{"commit", "-q", "--no-verify", "-m", "feat: the components"},
		{"init", "-q", "--bare", "-b", "main", origin},
		{"remote", "add", "origin", origin},
		{"push", "-q", "--no-verify", "origin", "main"},
		{"branch", "-q", "--set-upstream-to=origin/main"},
	} {
		if err := gitIn(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// trialBranches puts in origin each branch the trace's open pull
// requests name, from main: their code is not in the trace, their
// branches are, as the roles read them.
func (w *world) trialBranches(t *testing.T) {
	for _, mr := range w.state(t).MergeRequests {
		if mr.Closed || mr.Branch == "" {
			continue
		}
		if err := gitIn(w.repo, "push", "-q", "--no-verify", "origin", "main:refs/heads/"+mr.Branch); err != nil {
			t.Fatal(err)
		}
	}
}

var closes = regexp.MustCompile(`(?im)^(?:closes|fixes|resolves) #(\d+)`)
