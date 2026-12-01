package forge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The local forge's branch lives in the person's clone: a close deletes it
// only when no change is lost — merged, its tip pushed, or its base holding
// its change already — never one with a change nowhere else.
func TestLocalCloseMergeRequestDropsNoUnpushedCommit(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	repo := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	has := func(b string) bool {
		return exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/heads/"+b).Run() == nil
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	l := &Local{Repo: repo}
	open := func(b string, commit bool) {
		git("branch", b, "main")
		if commit {
			git("checkout", "-q", b)
			if err := os.WriteFile(filepath.Join(repo, strings.ReplaceAll(b, "/", "-")+".txt"), []byte(b+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git("add", "-A")
			git("commit", "-q", "-m", b)
			git("checkout", "-q", "main")
		}
		if _, err := l.OpenMergeRequest(b, "main", "t: "+b, "body", false); err != nil {
			t.Fatal(err)
		}
	}
	closeIt := func(b string) {
		if err := l.CloseMergeRequest(b, "Closed: superseded.", Marker("closed")); err != nil {
			t.Fatal(err)
		}
	}

	// Unpushed: its commit is nowhere else, the branch stays.
	open("workline/tester/1", true)
	closeIt("workline/tester/1")
	if !has("workline/tester/1") {
		t.Fatal("a branch with an unpushed commit was deleted")
	}

	// Unpushed, but its base holds its change already (another commit, the
	// same file): nothing is left to merge, nothing lost, the branch goes.
	git("checkout", "-q", "-b", "workline/tester/5", "main")
	if err := os.WriteFile(filepath.Join(repo, "t5.txt"), []byte("a test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "t5.txt")
	git("commit", "-q", "-m", "test: t5")
	git("checkout", "-q", "main")
	if _, err := l.OpenMergeRequest("workline/tester/5", "main", "t: 5", "body", false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "t5.txt"), []byte("a test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "other.txt"), []byte("main moved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "t5.txt", "other.txt")
	git("commit", "-q", "-m", "feat: elsewhere")
	closeIt("workline/tester/5")
	if has("workline/tester/5") {
		t.Fatal("a branch whose change its base holds was kept")
	}

	// Pushed: a remote-tracking branch holds its tip, the branch goes.
	open("workline/tester/2", true)
	git("update-ref", "refs/remotes/origin/workline/tester/2", "refs/heads/workline/tester/2")
	closeIt("workline/tester/2")
	if has("workline/tester/2") {
		t.Fatal("a pushed branch was kept")
	}

	// Pushed, then a commit more: that commit is nowhere else, it stays.
	open("workline/tester/3", true)
	git("update-ref", "refs/remotes/origin/workline/tester/3", "refs/heads/workline/tester/3")
	git("checkout", "-q", "workline/tester/3")
	if err := os.WriteFile(filepath.Join(repo, "more.txt"), []byte("more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "more.txt")
	git("commit", "-q", "-m", "more")
	git("checkout", "-q", "main")
	closeIt("workline/tester/3")
	if !has("workline/tester/3") {
		t.Fatal("a branch with a commit made since its push was deleted")
	}

	// Pushed, but checked out: never deleted from under the person.
	open("workline/tester/4", true)
	git("update-ref", "refs/remotes/origin/workline/tester/4", "refs/heads/workline/tester/4")
	git("checkout", "-q", "workline/tester/4")
	closeIt("workline/tester/4")
	git("checkout", "-q", "main")
	if !has("workline/tester/4") {
		t.Fatal("the checked-out branch was deleted")
	}
}
