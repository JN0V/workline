package simulator

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGitCallsSeeNoInheritedRepository: a shell that holds GIT_DIR,
// GIT_WORK_TREE, GIT_COMMON_DIR and GIT_INDEX_FILE, as one in a linked
// worktree or a git hook does, runs the simulator. Every git call it
// makes (the fixture's repository and its bare remote) and every one of
// the engine it starts sees none of them, and the repository they name
// is left as it was (#2672).
func TestGitCallsSeeNoInheritedRepository(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	// The person's clone the inherited variables point at.
	decoy := filepath.Join(work, "decoy")
	if err := os.MkdirAll(decoy, 0o755); err != nil {
		t.Fatal(err)
	}
	throwawayGit(t, decoy, "init", "-q", "-b", "main")
	config := filepath.Join(decoy, ".git", "config")
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// A git that writes down, at each call, which of them it sees.
	shim, log := filepath.Join(work, "bin"), filepath.Join(work, "git.log")
	if err := os.MkdirAll(shim, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s %%s %%s %%s %%s\\n' \"$1\" \"GIT_DIR${GIT_DIR+=set}\" \"GIT_WORK_TREE${GIT_WORK_TREE+=set}\" \"GIT_COMMON_DIR${GIT_COMMON_DIR+=set}\" \"GIT_INDEX_FILE${GIT_INDEX_FILE+=set}\" >> %q\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	for k, v := range map[string]string{
		"GIT_DIR": filepath.Join(decoy, ".git"), "GIT_WORK_TREE": decoy,
		"GIT_COMMON_DIR": filepath.Join(decoy, ".git"), "GIT_INDEX_FILE": filepath.Join(decoy, ".git", "index"),
	} {
		t.Setenv(k, v)
	}

	hermetic(t, work)
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"} {
		if v, ok := os.LookupEnv(name); ok {
			t.Errorf("after hermetic, the engine run in process inherits %s=%s", name, v)
		}
	}
	repo := filepath.Join(work, "sim", "repo")
	if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fixtureRepo(repo); err != nil {
		t.Fatal(err)
	}
	ours, _ := os.ReadFile(log)
	// The engine's binary, started as the rounds and the splits start it:
	// its doctor reads the repository with git.
	out, _ := engineCmd(repo, nil, "doctor").CombinedOutput()
	all, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == len(ours) {
		t.Fatalf("the engine started no git call; its output:\n%s", out)
	}
	if !strings.Contains(string(ours), "init ") {
		t.Fatalf("the fixture's git init did not run through the shim:\n%s", ours)
	}
	for i, line := range strings.Split(strings.TrimSpace(string(all)), "\n") {
		who := "the simulator"
		if i >= strings.Count(string(ours), "\n") {
			who = "the engine"
		}
		if strings.Contains(line, "=set") {
			t.Errorf("a git call of %s inherits a repository's variable: git %s", who, line)
		}
	}
	after, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the repository GIT_DIR named changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if _, err := os.Stat(filepath.Join(work, "sim", "origin.git", "HEAD")); err != nil {
		t.Errorf("origin.git is not the bare remote the fixture made: %v", err)
	}
}
