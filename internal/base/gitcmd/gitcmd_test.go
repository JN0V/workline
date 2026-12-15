package gitcmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "T"},
		{"config", "user.email", "t@example.invalid"},
	} {
		if _, err := Output(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A non-ASCII path comes out as it is stored, never quoted, whatever the
// repository's own setting.
func TestOutputNeverQuotesANonASCIIPath(t *testing.T) {
	dir := repo(t)
	if _, err := Output(dir, "config", "core.quotePath", "true"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "été.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Output(dir, "add", "."); err != nil {
		t.Fatal(err)
	}
	out, err := Output(dir, "ls-files")
	if err != nil || out != "été.md\n" {
		t.Errorf("ls-files = %q, %v; want %q", out, err, "été.md\n")
	}
}

func TestTrimmedTrimsAndCmdReadsItsInputAndEnv(t *testing.T) {
	dir := repo(t)
	out, err := Cmd{Dir: dir, Args: []string{"hash-object", "--stdin"}, Stdin: strings.NewReader("x\n")}.Output()
	if err != nil || !strings.HasSuffix(out, "\n") {
		t.Fatalf("hash-object = %q, %v", out, err)
	}
	if got, _ := Trimmed(dir, "hash-object", "--stdin"); got != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" { // the empty blob
		t.Errorf("no input, trimmed: %q", got)
	}
	got, err := Cmd{Dir: dir, Args: []string{"var", "GIT_AUTHOR_IDENT"}, Env: []string{"GIT_AUTHOR_NAME=Envy"}}.Output()
	if err != nil || !strings.HasPrefix(got, "Envy ") {
		t.Errorf("env: %q, %v", got, err)
	}
}

// A failure says the subcommand, the exit and what git said; its exit is
// git's, an *exec.ExitError still.
func TestErrorSaysWhatGitSaid(t *testing.T) {
	dir := repo(t)
	out, err := Output(dir, "-c", "x.y=z", "rev-parse", "--verify", "nope")
	var e *Error
	if out != "" || !errors.As(err, &e) {
		t.Fatalf("got %q, %v", out, err)
	}
	if e.ExitCode() != 128 || !strings.HasPrefix(err.Error(), "git rev-parse: exit status 128: fatal: ") {
		t.Errorf("error %q, exit %d", err, e.ExitCode())
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Error("not an *exec.ExitError")
	}
	_, err = Output(dir, "show-ref", "--verify", "--quiet", "refs/heads/absent")
	if !errors.As(err, &e) || e.Stderr != "" || e.ExitCode() != 1 {
		t.Errorf("said nothing: %v", err)
	}
	// Nothing to commit: git says it on its output.
	_, err = Output(dir, "commit", "-q", "-m", "x")
	if err == nil || !strings.Contains(err.Error(), "nothing to commit") {
		t.Errorf("commit: %v", err)
	}
}

func TestErrorWhenGitDoesNotRun(t *testing.T) {
	_, err := Output(filepath.Join(t.TempDir(), "absent"), "status")
	var e *Error
	if !errors.As(err, &e) || e.ExitCode() != 128 {
		t.Errorf("absent folder: %v", err)
	}
	e = &Error{Args: []string{"status"}, Err: exec.ErrNotFound}
	if e.ExitCode() != -1 || e.Error() != "git status: "+exec.ErrNotFound.Error() {
		t.Errorf("%q, %d", e, e.ExitCode())
	}
}

// A name git quotes on a line — a quote, a backslash, a tab — and a first
// name starting with a space come out as they are stored.
func TestPathsReadsNamesGitQuotes(t *testing.T) {
	dir := repo(t)
	names := []string{" lead.md", "a \"b\".md", "back\\slash.md", "tab\there.md", "été/x.md"}
	for _, n := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Output(dir, "add", "."); err != nil {
		t.Fatal(err)
	}
	got, err := Paths(dir, "ls-files")
	want := []string{" lead.md", "a \"b\".md", "back\\slash.md", "tab\there.md", "été/x.md"}
	if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Paths(ls-files) = %q, %v; want %q", got, err, want)
	}
	if got, err := Paths(dir, "-c", "x.y=z", "ls-files", "--", "a*"); err != nil || len(got) != 1 || got[0] != "a \"b\".md" {
		t.Errorf("Paths with an option before the subcommand and a pathspec = %q, %v", got, err)
	}
	if got, err := Paths(dir, "ls-files", "--", "absent"); err != nil || got != nil {
		t.Errorf("Paths of nothing = %q, %v; want nil", got, err)
	}
}
