package landing

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// refusesComments is a simulated forge that refuses every comment.
type refusesComments struct{ *forge.Fake }

func (refusesComments) Sticky(forge.Target, string, string, bool) error {
	return errors.New("HTTP 403: Resource not accessible by integration")
}

// A refused hold stops nothing else (#3296): given the documentalist's
// pull request, a person's comment waiting on it, then an accepted one,
// when the forge refuses the comment that says the hold, then the run
// says so and goes on: the accepted one gets its auto-merge.
func TestFollowGoesOnPastAHoldTheForgeRefuses(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	repo, run, write := gitRepo(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	run("init", "-q", "--bare", "-b", "main", origin)
	run("remote", "add", "origin", origin)
	write("a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "first")
	run("push", "-q", "origin", "main")
	run("checkout", "-q", "-b", "workline/developer/3")
	write("b.txt", "b\n")
	run("add", "b.txt")
	run("commit", "-q", "-m", "feat: b", "-m", "Workline-Role: developer")
	run("push", "-q", "origin", "workline/developer/3")
	run("checkout", "-q", "main")

	state := `{"issues": [],
		"statuses": [{"commit": "workline/developer/3", "name": "workline/verdict", "state": "success", "description": "pass: the line passed, every agent's review whole", "by": "workline-bot"}],
		"merge-requests": [
		{"id": 9, "branch": "workline/documentalist/suspect", "base": "main", "author": "workline-bot", "bot": true, "labels": [],
			"comments": [{"body": "Please fix line 12.", "author": "lee", "insider": true, "created": "2026-01-04T09:11:00Z"}]},
		{"id": 10, "branch": "workline/developer/3", "base": "main", "author": "dana",
			"labels": ["workline:accepted"],
			"label-events": [{"label": "workline:accepted", "added": true, "author": "dana", "insider": true, "writer": true, "created": "2026-01-04T10:00:00Z"}],
			"pushes": [{"head": "workline/developer/3", "at": "2026-01-04T09:00:00Z"}],
			"comments": []}]}`
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	f := refusesComments{&forge.Fake{Path: path, Repo: repo}}

	res := &runner.Result{}
	o := FollowOptions{Repo: repo, Base: "main", Merge: "cautious"}
	if _, err := mergePolicy(f, o, false, res, map[string]kept{}); err != nil {
		t.Fatalf("the run stopped on a refused hold: %v", err)
	}
	said := map[string]string{}
	for _, x := range res.Findings {
		said[x.Where+" "+x.Rule] = x.Message
	}
	if _, ok := said[forge.MergeRef(f, 9)+" comments-unread"]; !ok {
		t.Errorf("the refused hold is not said: %v", said)
	}
	if _, ok := said[forge.MergeRef(f, 10)+" auto-merge-on"]; !ok {
		t.Errorf("the accepted pull request got no auto-merge: %v", said)
	}
}
