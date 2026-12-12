package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// runLimit is the longest a run of the built workline may take in a test: a
// hung `git` under it ends the test in a minute, not in go test's -timeout.
const runLimit = 60 * time.Second

// groupCmd is name run in a session of its own (no /dev/tty), bounded: at
// runLimit, or a few seconds before go test's own -timeout, the whole group
// is killed, workline and the git it waits for, and the test is failed by
// the caller through timedOut. The group is killed again when the test ends,
// so that nothing the run started outlives it (#2395). The returned cancel
// must be called once the command ended.
func groupCmd(t *testing.T, name string, args ...string) (cmd *exec.Cmd, timedOut func() bool, limit time.Duration, cancel func()) {
	t.Helper()
	limit = runLimit
	if d, ok := t.Deadline(); ok {
		if left := time.Until(d) - 5*time.Second; left < limit {
			limit = left
		}
		if limit < time.Second {
			limit = time.Second
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), limit)
	cmd = exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return killCmdGroup(cmd) }
	cmd.WaitDelay = 2 * time.Second
	t.Cleanup(func() { _ = killCmdGroup(cmd) })
	cancel = func() {
		// What the run forked and left behind, in its session, dies with it.
		_ = killCmdGroup(cmd)
		stop()
	}
	return cmd, func() bool { return ctx.Err() == context.DeadlineExceeded }, limit, cancel
}

// killCmdGroup kills what is left of cmd's process group, as killGroup in
// internal/runner/agent does: the command started a session of its own, so its pid
// is its group's.
func killCmdGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

var (
	realGitOnce sync.Once
	realGitPath string
	realGitErr  error
)

// realGit is the path of the real git, looked up once per test binary on
// the PATH it started with, never in a temporary folder: a fake `git` a test
// put first on PATH is never taken for the real one, so fakes stacked by one
// test, or by a test that runs another, all reach the real git (#2395).
func realGit() (string, error) {
	realGitOnce.Do(func() {
		tmp := []string{os.TempDir()}
		if r, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
			tmp = append(tmp, r)
		}
		under := func(p string) bool {
			for _, d := range tmp {
				if p == d || strings.HasPrefix(p, d+string(filepath.Separator)) {
					return true
				}
			}
			return false
		}
		realGitErr = exec.ErrNotFound
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if dir == "" || !filepath.IsAbs(dir) {
				continue
			}
			p, err := exec.LookPath(filepath.Join(dir, "git"))
			if err != nil {
				continue
			}
			if r, err := filepath.EvalSymlinks(p); err == nil && (under(r) || under(p)) {
				continue
			}
			if isFakeGit(p) {
				continue
			}
			realGitPath, realGitErr = p, nil
			return
		}
	})
	return realGitPath, realGitErr
}

// isFakeGit tells a fake `git` of these tests: a script that hands on to
// $FAKE_GIT_REAL.
func isFakeGit(p string) bool {
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 2 || string(b[:2]) != "#!" {
		return false
	}
	return strings.Contains(string(b), "FAKE_GIT_REAL")
}
