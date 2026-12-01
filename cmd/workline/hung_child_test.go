package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// boundedRun runs name in dir with a deadline, in a session of its own; at
// the deadline it kills the whole group, and says so.
func boundedRun(t *testing.T, limit time.Duration, dir, name string, args ...string) (out string, timedOut bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var o bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &o
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) && ctx.Err() == nil {
		t.Fatal(err)
	}
	return o.String(), ctx.Err() != nil
}

// processesIn lists the processes ("pid command line") that run from, or
// have as their folder, a path under root.
func processesIn(t *testing.T, root string) []string {
	t.Helper()
	ents, err := os.ReadDir("/proc")
	if err != nil {
		t.Skipf("no /proc here: %v", err)
	}
	roots := []string{root}
	if r, err := filepath.EvalSymlinks(root); err == nil && r != root {
		roots = append(roots, r)
	}
	var found []string
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		raw, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		cmdline := strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))
		cwd, _ := os.Readlink("/proc/" + e.Name() + "/cwd")
		exe, _ := os.Readlink("/proc/" + e.Name() + "/exe")
		for _, r := range roots {
			if strings.Contains(cmdline, r) || strings.HasPrefix(cwd, r) || strings.HasPrefix(exe, r) {
				found = append(found, e.Name()+" "+cmdline)
				break
			}
		}
	}
	return found
}

// Stacked fakes reach the real git
// Given a test that calls `fakeGitOnPath` twice,
// When `workline docs --json --ai none` runs,
// Then it ends within 30 s and `git rev-parse --show-toplevel` answers the
// repository's root.
func TestStackedFakesReachTheRealGit(t *testing.T) {
	sinceEnv(t)
	bin := sinceBuild(t)
	repo := docsJSONRepo(t)
	fakeGitOnPath(t, "", "fatal: simulated failure of the listing", "128")
	fakeGitOnPath(t, "", "fatal: simulated failure of the listing", "128")

	out, timedOut := boundedRun(t, 10*time.Second, repo, "git", "rev-parse", "--show-toplevel")
	if timedOut {
		t.Errorf("git rev-parse --show-toplevel did not end in 10 s (the fakes call each other):\n%s", out)
	} else {
		want, _ := filepath.EvalSymlinks(repo)
		got, _ := filepath.EvalSymlinks(strings.TrimSpace(out))
		if got != want {
			t.Errorf("git rev-parse --show-toplevel = %q, want %q", strings.TrimSpace(out), repo)
		}
	}

	out, timedOut = boundedRun(t, 30*time.Second, repo, bin, "docs", "--repo", repo, "--json", "--ai", "none")
	if timedOut {
		t.Errorf("workline docs --json --ai none did not end in 30 s:\n%s", out)
	}
}

// A hung child dies with the test
// Given a fake `git` that sleeps forever,
// When the run helper hits its timeout,
// Then the helper fails the test, and `ps` shows no process from that test's
// folder afterwards.
//
// Nothing left after a timeout
// Given a hanging test run with `go test -timeout 20s`,
// When it times out,
// Then no `workline` nor fake `git` process from `/tmp/Test*` is still
// running.
//
// The test runs itself twice: with WORKLINE_TEST_HUNG_CHILD set it is the
// hanging test (a `workline` that calls a `git` sleeping forever, run by
// sweepRun, which must end it and fail); without, it re-runs itself so, in
// a temporary folder of its own, with `-test.timeout=20s`, and checks what
// is left of it.
func TestHungChildDiesWithTheTest(t *testing.T) {
	if os.Getenv("WORKLINE_TEST_HUNG_CHILD") != "" {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nsleep 1000\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		prog := filepath.Join(dir, "workline")
		if err := os.WriteFile(prog, []byte("#!/bin/sh\ngit rev-parse --show-toplevel\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		sweepRun(t, prog, dir)
		return
	}

	self, err := os.Executable()
	if err != nil {
		t.Skipf("no test binary: %v", err)
	}
	if _, err := os.ReadDir("/proc"); err != nil {
		t.Skipf("no /proc here: %v", err)
	}
	root := t.TempDir()
	t.Cleanup(func() {
		for _, p := range processesIn(t, root) {
			if pid, err := strconv.Atoi(strings.Fields(p)[0]); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	t.Setenv("TMPDIR", root)
	t.Setenv("WORKLINE_TEST_HUNG_CHILD", "1")

	out, timedOut := boundedRun(t, 45*time.Second, root, self,
		"-test.run=^TestHungChildDiesWithTheTest$", "-test.timeout=20s", "-test.v")
	if timedOut {
		t.Errorf("the hanging test was still running after 45 s:\n%s", out)
	}
	if strings.Contains(out, "panic: test timed out") {
		t.Errorf("the run helper did not end the hung child before go test's timeout:\n%s", out)
	}
	if !strings.Contains(out, "--- FAIL: TestHungChildDiesWithTheTest") {
		t.Errorf("the hanging test was not failed by the run helper:\n%s", out)
	}

	var left []string
	for i := 0; i < 20; i++ {
		if left = processesIn(t, root); len(left) == 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(left) > 0 {
		t.Errorf("processes of the test's folder still running:\n%s", strings.Join(left, "\n"))
	}
}
