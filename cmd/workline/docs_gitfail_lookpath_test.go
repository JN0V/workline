//go:build linux

package main

import "os/exec"

// lookPath is the path of name; for git, the real git, never a fake `git` a
// test put first on PATH (#2395).
func lookPath(name string) (string, error) {
	if name == "git" {
		return realGit()
	}
	return exec.LookPath(name)
}
