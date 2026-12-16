package gitrange

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRanges(t *testing.T) {
	for _, c := range []struct{ rng, args, head, base string }{
		{"a..b", "a..b", "b", "a"},
		{"b", "b", "b", ""},
		{"m ^x ^y", "m ^x ^y", "m", "x"},
		{"a...b", "a...b", "b", "a"},
		{"a..", "a..", "HEAD", "a"},
	} {
		if got := strings.Join(Args(c.rng), " "); got != c.args || Head(c.rng) != c.head || Base(c.rng) != c.base {
			t.Errorf("%q: %q %q %q", c.rng, got, Head(c.rng), Base(c.rng))
		}
	}
}

// MainRef finds main fetched from origin only where asked, the local one
// as a fallback where asked too, and origin's default branch first.
func TestMainRef(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	origin, repo := t.TempDir(), t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(origin, "init", "-q", "--bare", "-b", "trunk")
	git(repo, "init", "-q", "-b", "main")
	git(repo, "commit", "-q", "--allow-empty", "-m", "one")
	if got := MainRef(repo, Fetched); got != "" {
		t.Errorf("nothing fetched: %q", got)
	}
	if got := MainRef(repo, Fetched, Local); got != Local+"main" {
		t.Errorf("local main: %q", got)
	}
	git(repo, "remote", "add", "origin", origin)
	git(repo, "push", "-q", "origin", "main", "main:trunk")
	if got := MainRef(repo, Fetched, Local); got != Fetched+"main" {
		t.Errorf("fetched main: %q", got)
	}
	git(repo, "remote", "set-head", "origin", "trunk")
	if got := MainRef(repo, Fetched); got != Fetched+"trunk" {
		t.Errorf("origin's default branch: %q", got)
	}
}
