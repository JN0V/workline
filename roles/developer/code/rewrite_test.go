package developer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// A test dropped is taken out only on the issue's Draft's record read,
// that record no longer naming it (#2638).
func TestTakeRewritesDropsOnARecordReadOnly(t *testing.T) {
	asked := []devmark.Asked{{Key: "tester|tests/a.sh|dropped", Where: "tests/a.sh", Holds: testerHolds}}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/b.sh": "b1"}}); len(kept) != 1 || taken["tests/a.sh"] != "" || len(taken) != 1 {
		t.Errorf("a test the record dropped: kept %v, taken %v", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("no Draft read: kept %v, taken %v, want none", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/a.sh": "a1"}}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("a test the record still names: kept %v, taken %v, want none", kept, taken)
	}
}

func TestTakenAcceptanceFollowsTheDraft(t *testing.T) {
	got := takenAcceptance([]string{"tests/old.sh", "tests/zero.sh"}, map[string]string{"tests/old.sh": "", "tests/new.sh": "n1"})
	if want := []string{"tests/new.sh", "tests/zero.sh"}; !slices.Equal(got, want) {
		t.Errorf("takenAcceptance = %v, want %v", got, want)
	}
}

// The base's change to a frozen file, merged in clean, is no rewrite of
// the tester's while its branch is where the head took it from; a file
// the base renamed away is asked back.
func TestRewriteNotAskedWhereTheDraftDidNotMove(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "workline/tester/issue-1")
	if err := os.WriteFile(filepath.Join(repo, "spec.sh"), []byte("own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "test: own")
	tip := git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "workline/developer/1")
	if err := os.WriteFile(filepath.Join(repo, "spec.sh"), []byte("main\nown\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "-am", "main merged in")
	l := &forge.Local{Repo: repo}
	draft, err := l.OpenMergeRequest("workline/tester/issue-1", "main", "test: own", "Refs #1", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Comment(forge.Target{Kind: "merge-request", ID: draft}, fmt.Sprintf(`<!-- workline:tester-record {"issue":1,"base":"main","files":{"spec.sh":%q}} -->`, git("rev-parse", tip+":spec.sh")), forge.Marker("sticky=tester/"+testmark.DraftRecordKey)); err != nil {
		t.Fatal(err)
	}
	a := devmark.Act{Act: "code", Issue: 1, Acceptance: []string{"spec.sh"}}
	mr := forge.MergeRequest{Base: "main"}
	for from, want := range map[string]int{tip: 0, "": 1} {
		a.From = from
		if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || len(got) != want {
			t.Errorf("from %q: %d asked, %v; want %d", from, len(got), err, want)
		}
	}
	a.From = tip
	git("mv", "spec.sh", "core.sh")
	git("commit", "-q", "-m", "main merged in, the file renamed")
	if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || len(got) != 1 {
		t.Errorf("the file gone from the head: %d asked, %v; want 1", len(got), err)
	}
}
