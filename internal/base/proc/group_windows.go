//go:build windows

package proc

import "os/exec"

// InGroup leaves cmd as it starts on Windows: its time cap kills the
// process itself, not the children it started.
func InGroup(*exec.Cmd) {}

// KillGroup does nothing on Windows, as InGroup.
func KillGroup(*exec.Cmd) {}
