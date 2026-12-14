package landing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner"
)

// unreadQueue is a forge whose read of the base's own merge queue or train
// fails, as an API error does.
type unreadQueue struct{ *forge.Fake }

func (unreadQueue) NativeQueue(string) (bool, error) {
	return false, errors.New("the forge answered HTTP 500")
}

// Given three accepted pull requests held behind, green, on a base whose
// merge queue or train cannot be read, When main moves, Then workline's own
// queue updates none of them, nothing is pushed, a warning says so, and the
// summary names no head of the queue.
func TestOwnQueueUpdatesNothingWhenTheForgesQueueIsUnread(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI", "WORKLINE_CLOCK"} {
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
	write("README.md", "A project.\n")
	run("add", "README.md")
	run("commit", "-qm", "docs: a project")
	run("init", "-q", "--bare", origin)
	run("remote", "add", "origin", origin)
	run("push", "-q", "origin", "main")
	state := forge.FakeState{}
	for i := 1; i <= 3; i++ {
		branch := fmt.Sprintf("%s%d", devmark.Branch, i)
		run("checkout", "-qb", branch, "main")
		write(fmt.Sprintf("PART%d.md", i), fmt.Sprintf("Part %d.\n", i))
		run("add", ".")
		run("commit", "-qm", fmt.Sprintf("docs: part %d", i), "-m", runner.OwnTrailer+": developer")
		run("push", "-q", "origin", branch)
		run("checkout", "-q", "main")
		state.Statuses = append(state.Statuses, forge.FakeStatus{Commit: branch, Name: "workline/verdict", State: "success", Description: "pass: the line passed, every agent's review whole", By: "workline-bot"})
		state.MergeRequests = append(state.MergeRequests, forge.FakeItem{
			ID: 10 + i, Branch: branch, Base: "main", Author: "dana", Labels: []string{"workline:accepted"},
			LabelEvents: []forge.LabelEvent{{Label: "workline:accepted", Added: true, Writer: true, Note: forge.Note{Author: "dana", Insider: true, Created: "2026-01-04T09:00:00Z"}}},
			AutoMerge:   true, AutoMergeAt: fmt.Sprintf("2026-01-04T09:0%d:00Z", i), AutoMergeBy: "workline-bot",
			Checks: "success", Behind: true, Pushes: []forge.FakePush{{Head: branch, At: "2026-01-04T08:55:00Z"}}, Comments: []forge.FakeComment{},
		})
	}
	write("MORE.md", "More.\n")
	run("add", "MORE.md")
	run("commit", "-qm", "docs: more")
	run("push", "-q", "origin", "main")
	if err := os.MkdirAll(filepath.Join(repo, ".workline"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(".workline/config.yaml", "merge: {autonomy: cautious}\n")
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	before := run("ls-remote", "origin")
	f := unreadQueue{&forge.Fake{Path: file, Repo: repo}}
	res := &runner.Result{}
	sum, err := mergePolicy(f, FollowOptions{Repo: repo, Base: "main", Merge: "cautious"}, forge.KeepsBranches(f), res, map[string]kept{})
	if err != nil {
		t.Fatal(err)
	}
	warned := false
	for _, x := range res.Findings {
		if x.Rule == "merge-refused" {
			t.Errorf("%s said behind for its developer though the forge's queue is unread", x.Where)
		}
		warned = warned || x.Level == "warn"
	}
	if !warned {
		t.Errorf("no warning said the forge's queue is unread; findings: %+v", res.Findings)
	}
	if strings.Contains(sum, "head of the queue") || strings.Contains(sum, "queued, position") {
		t.Errorf("the summary names workline's own queue: %q", sum)
	}
	if after := run("ls-remote", "origin"); after != before {
		t.Errorf("something was pushed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}
