package states

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// Wait said (#3175): given the developer's pull request whose head the
// line's verdict, kept as GitHub keeps it, blocks, when a person reads
// the issue's wait, then it names the developer, never "its review, its
// checks, then its merge" alone; a head the line passed still reads so.
func TestBlockedPullRequestWaitsOnTheDeveloper(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	git("commit", "-q", "--allow-empty", "-m", "the developer's")
	head := git("rev-parse", "HEAD")
	git("update-ref", "refs/remotes/origin/workline/developer/3", head)

	data, _ := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{ID: 3, Title: "Multiply", Labels: []string{}}}})
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path, Repo: repo}
	mr := forge.MergeRequest{ID: 2, Branch: "workline/developer/3"}
	doing := routing.State{Name: doingState, Label: "workline:developing"}
	waits := func() string {
		t.Helper()
		res := &Result{}
		mrWaits(res, f, repo, doing, forge.Issue{ID: 3}, mr)
		if len(res.Findings) != 1 {
			t.Fatalf("findings %v, want the wait alone", res.Findings)
		}
		return res.Findings[0].Message
	}

	if err := f.KeepVerdict(head, "pass", "every step passed"); err != nil {
		t.Fatal(err)
	}
	if got := waits(); !strings.Contains(got, "its review, its checks, then its merge") {
		t.Errorf("passed head: wait %q, want its review, its checks, then its merge", got)
	}
	if err := f.KeepVerdict(head, "red", "[over-threshold] the line's verdict on its head is block (gate:lint block): over-threshold"); err != nil {
		t.Fatal(err)
	}
	got := waits()
	if !strings.Contains(got, "waits on the developer: the line's verdict blocks its pull request #2 at its head "+head[:7]) || strings.Contains(got, "its review, its checks") {
		t.Errorf("blocked head: wait %q, want the developer named, at %s", got, head[:7])
	}
}
