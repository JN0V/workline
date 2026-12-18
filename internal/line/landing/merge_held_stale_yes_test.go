package landing

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// Held by a person's comment, its head pushed after the yes: given a
// pull request dana accepted, a new head pushed since, then a comment of
// dana's no role answered, when the merge policy weighs it, then the
// label is taken off with the merge-reset notice and the pull request is
// held for the comment, so dana's yes put again is a new one.
func TestHeldByACommentAStaleYesIsTakenOff(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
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
	run("checkout", "-q", "-b", "feat/sessions")
	write("b.txt", "b\n")
	run("add", "b.txt")
	run("commit", "-q", "-m", "feat: b")
	accepted := run("rev-parse", "HEAD")
	write("c.txt", "c\n")
	run("add", "c.txt")
	run("commit", "-q", "-m", "feat: c")
	run("push", "-q", "origin", "feat/sessions")
	run("checkout", "-q", "main")

	state := `{"issues": [], "merge-requests": [{"id": 7, "branch": "feat/sessions", "base": "main", "author": "zed",
		"labels": ["workline:accepted"],
		"label-events": [{"label": "workline:accepted", "added": true, "author": "dana", "insider": true, "writer": true, "created": "2026-01-04T10:00:00Z"}],
		"pushes": [{"head": "` + accepted + `", "at": "2026-01-04T09:00:00Z", "by": "zed"}, {"head": "feat/sessions", "at": "2026-01-05T07:31:00Z", "by": "zed"}],
		"comments": [{"body": "Wait: does this keep a revoked token valid?", "author": "dana", "insider": true, "created": "2026-01-05T07:31:48Z"}]}]}`
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path, Repo: repo}

	res := &runner.Result{}
	o := FollowOptions{Repo: repo, Base: "main", Merge: "cautious"}
	if _, err := mergePolicy(f, o, false, res, map[string]kept{}); err != nil {
		t.Fatal(err)
	}

	open, err := f.ListMergeRequests()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(open, func(m forge.MergeRequest) bool { return m.ID == 7 }); i < 0 || slices.Contains(open[i].Labels, "workline:accepted") {
		t.Errorf("open merge requests %+v; want #7 with the stale `workline:accepted` taken off", open)
	}
	notes, err := f.Comments(forge.Target{Kind: "merge-request", ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(notes, func(c string) bool { return strings.Contains(c, "<!-- workline:merge-reset=") }) {
		t.Errorf("no merge-reset notice among %q", notes)
	}
	var rules []string
	for _, x := range res.Findings {
		rules = append(rules, x.Rule)
	}
	if !slices.Contains(rules, "accepted-reset") || !slices.Contains(rules, "persons-comment-open") {
		t.Errorf("findings %v; want accepted-reset and persons-comment-open", rules)
	}
}
