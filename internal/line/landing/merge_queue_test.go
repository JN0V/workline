package landing

import (
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner"
)

// A pending head whose update's time cannot be read (its tip not in the
// clone) keeps its place: it is not taken for a wait past 30 minutes, and
// the next one in the queue is not updated in the same run.
func TestOwnQueueKeepsAPendingHeadWhoseTimeIsUnread(t *testing.T) {
	repo, _, _ := gitRepo(t)
	updated := false
	entry := func(n, checks, head string) *inLine {
		return &inLine{
			where: "#" + n, ready: true,
			mr: forge.MergeRequest{Here: true, Branch: devmark.Branch + "queue-" + n},
			st: forge.MergeState{Behind: true, AutoMerge: true, Checks: checks, Head: head, AutoMergeAt: "2026-11-28T10:0" + n + ":00Z"},
			up: func(bool, string) (bool, error) { updated = true; return true, nil },
		}
	}
	q := []*inLine{entry("1", "pending", strings.Repeat("d", 40)), entry("2", "success", "")}
	sum, err := ownQueue(nil, FollowOptions{Repo: repo, Base: "main"}, &runner.Result{}, q, "")
	if err != nil {
		t.Fatal(err)
	}
	if updated || !strings.Contains(sum, "#1: head of the queue, its checks pending") || !strings.Contains(sum, "#2: queued, position 2") {
		t.Fatalf("the pending head lost its place: updated %v, %q", updated, sum)
	}
}

// The head the queue updated, no longer behind, its checks pending, stays
// in the queue: its tip is workline's merge of the base into its branch.
// One up to date otherwise, a commit of its own on top, is not queued.
func TestQueueUpdatedKeepsTheHeadTheQueueMergedInto(t *testing.T) {
	repo, run, write := gitRepo(t)
	write("A.md", "a\n")
	run("add", "A.md")
	run("commit", "-qm", "docs: a")
	branch := devmark.Branch + "3"
	run("checkout", "-qb", branch)
	write("B.md", "b\n")
	run("add", "B.md")
	run("commit", "-qm", "docs: b")
	run("checkout", "-q", "main")
	write("C.md", "c\n")
	run("add", "C.md")
	run("commit", "-qm", "docs: c")
	run("checkout", "-q", branch)
	run("merge", "-q", "--no-ff", "main", "-m", "Merge branch 'main' into "+branch, "-m", "Workline-Role: developer")
	merged := run("rev-parse", "HEAD")
	write("D.md", "d\n")
	run("add", "D.md")
	run("commit", "-qm", "docs: d")
	own := run("rev-parse", "HEAD")
	o := FollowOptions{Repo: repo, Base: "main"}
	entry := func(head, checks string, behind bool) *inLine {
		return &inLine{mr: forge.MergeRequest{Here: true, Branch: branch}, st: forge.MergeState{AutoMerge: true, Behind: behind, Checks: checks, Head: head}}
	}
	if e := entry(merged, "pending", false); !queueUpdated(o, e) || !e.ready {
		t.Fatalf("the head the queue updated, its checks pending, was not kept: ready %v", e.ready)
	}
	for name, e := range map[string]*inLine{
		"its own commit on top": entry(own, "pending", false),
		"its checks green":      entry(merged, "success", false),
		"behind again":          entry(merged, "pending", true),
	} {
		if queueUpdated(o, e) {
			t.Errorf("%s: taken for the head the queue updated", name)
		}
	}
}
