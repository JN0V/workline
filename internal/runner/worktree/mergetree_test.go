package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
)

// A merge settled in memory: the markers git left are found, a file laid
// whole takes them out, an executable file stays one, and the bundle
// carries the settled tree to a clone that holds both parents only.
func TestSettledAndBundled(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	repo := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(text string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "spec.sh"), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
		git(repo, "add", "spec.sh")
		git(repo, "commit", "-q", "-m", "spec")
		return git(repo, "rev-parse", "HEAD")
	}
	git(repo, "init", "-q", "-b", "main")
	commit("one\n")
	git(repo, "checkout", "-q", "-b", "side")
	head := commit("one\nside\n")
	git(repo, "checkout", "-q", "main")
	base := commit("one\nmain\n")
	fresh := filepath.Join(t.TempDir(), "fresh")
	git(repo, "clone", "-q", repo, fresh)

	tree, files, err := MergeTree(repo, head, base)
	if err != nil || !slices.Equal(files, []string{"spec.sh"}) {
		t.Fatalf("MergeTree: in conflict %v, %v; want spec.sh", files, err)
	}
	merged, err := MergeCommit(repo, tree, head, base, "merged")
	if err != nil {
		t.Fatal(err)
	}
	if left := MarkersLeft(repo, merged, files); !slices.Equal(left, files) {
		t.Errorf("MarkersLeft on git's merge = %v, want %v", left, files)
	}
	settled, err := Settled(repo, merged, []intent.Intention{{Kind: "patch", Value: map[string]any{"file": "spec.sh", "content": "one\nside\nmain\n"}}})
	if err != nil {
		t.Fatal(err)
	}
	if left := MarkersLeft(repo, settled, files); len(left) > 0 {
		t.Errorf("MarkersLeft once settled = %v, want none", left)
	}
	if got := git(repo, "ls-tree", settled, "spec.sh"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("an executable file settled is %q, want its mode kept", got)
	}
	bundle := filepath.Join(t.TempDir(), "merge.bundle")
	if err := BundleMerge(bundle, repo, settled, head, base); err != nil {
		t.Fatal(err)
	}
	git(fresh, "bundle", "unbundle", bundle)
	if got := git(fresh, "show", settled+":spec.sh"); got != "one\nside\nmain" {
		t.Errorf("the settled file in a fresh clone = %q", got)
	}
}
