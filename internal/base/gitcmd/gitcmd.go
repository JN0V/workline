// Package gitcmd runs git: one call, its output, and what git said on
// failure. Paths come out as git stores them, never quoted for being
// non-ASCII (core.quotePath=off).
package gitcmd

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Cmd is one call of git.
type Cmd struct {
	Dir   string    // the repository, git's -C; "" is the process's own folder
	Args  []string  // git's arguments, the subcommand first
	Env   []string  // added to the process's environment
	Stdin io.Reader // what git reads; nil is nothing
}

// Output runs the call and returns what git printed on its output,
// untouched. A failure is an *Error, its output left out.
func (c Cmd) Output() (string, error) {
	args := []string{"-c", "core.quotePath=off"}
	if c.Dir != "" {
		args = append([]string{"-C", c.Dir}, args...)
	}
	cmd := exec.Command("git", append(args, c.Args...)...)
	if c.Env != nil {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	cmd.Stdin = c.Stdin
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", &Error{Args: c.Args, Stdout: out.String(), Stderr: errOut.String(), Err: err}
	}
	return out.String(), nil
}

// Output is git args in dir: what it printed, untouched.
func Output(dir string, args ...string) (string, error) {
	return Cmd{Dir: dir, Args: args}.Output()
}

// Trimmed is Output with the blank around it trimmed: a hash, a ref, a
// count; never a list of paths, whose first may start with a space
// (Paths reads those).
func Trimmed(dir string, args ...string) (string, error) {
	out, err := Output(dir, args...)
	return strings.TrimSpace(out), err
}

// Paths is git args in dir, -z added after the subcommand, split on NUL:
// the paths of a list as `diff --name-only`, `ls-files` or `ls-tree
// --name-only` print it, as git stores them. -z alone turns git's quoting
// off for a name holding a quote, a backslash or a tab; nothing is
// trimmed, so a name keeps its leading space. The empty fields are left
// out; nil when there are none.
func Paths(dir string, args ...string) ([]string, error) {
	out, err := Output(dir, withZ(args)...)
	if err != nil {
		return nil, err
	}
	return Split(out), nil
}

// Split is git's -z output cut on NUL, the empty fields left out; nil
// when there are none.
func Split(out string) []string {
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// withZ is args with -z after the subcommand.
func withZ(args []string) []string {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-c" || a == "-C":
			i++
		case !strings.HasPrefix(a, "-"):
			return append(append(append([]string{}, args[:i+1]...), "-z"), args[i+1:]...)
		}
	}
	return append(append([]string{}, args...), "-z")
}

// Error is a call of git that failed.
type Error struct {
	Args           []string
	Stdout, Stderr string // as git printed them
	Err            error  // *exec.ExitError when git ran
}

// Error is "git <subcommand>: <exit>: <what git said>"; what it printed
// on its output when it said nothing else, as `git commit` with nothing
// to commit.
func (e *Error) Error() string {
	msg := "git " + subcommand(e.Args) + ": " + e.Err.Error()
	if said := cmp.Or(strings.TrimSpace(e.Stderr), strings.TrimSpace(e.Stdout)); said != "" {
		msg += ": " + said
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// ExitCode is git's exit status; -1 when git did not run or was killed.
func (e *Error) ExitCode() int {
	var exit *exec.ExitError
	if errors.As(e.Err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// subcommand is the first argument that is no option of git's own.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-c" || a == "-C":
			i++
		case !strings.HasPrefix(a, "-"):
			return a
		}
	}
	return strings.Join(args, " ")
}
