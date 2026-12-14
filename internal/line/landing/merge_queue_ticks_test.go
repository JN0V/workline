package landing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner"
)

// One update per merge (#2363): three accepted developer pull requests
// behind main, `workline follow` run each tick until all three merge, the
// simulated forge between ticks as a repository requiring branches up to
// date does it: a branch pushed runs its checks, pending one tick then
// green; one up to date, its checks green, its auto-merge on, merges, and
// main moves on, leaving the others behind. The engine merges nothing in:
// it says the head of the queue behind, and the developer's round, simulated
// between ticks, merges main into it (decision 12). Main is merged into
// them 3 times in all, one per merge: the head the queue said behind keeps
// its place while its checks run, so the next is not said behind too early
// (5 before).
func TestOwnQueueUpdatesOncePerMerge(t *testing.T) {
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
			Checks: "success", Pushes: []forge.FakePush{{Head: branch, At: "2026-01-04T08:55:00Z"}},
			Comments: []forge.FakeComment{},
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

	file := filepath.Join(t.TempDir(), "forge.json")
	save := func() {
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func() {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		state = forge.FakeState{}
		if err := json.Unmarshal(data, &state); err != nil {
			t.Fatal(err)
		}
	}
	// The clone follows the forge's branches, as a fresh checkout each tick.
	sync := func() {
		run("fetch", "-q", "origin")
		run("reset", "-q", "--hard", "origin/main")
		for _, mr := range state.MergeRequests {
			run("update-ref", "refs/heads/"+mr.Branch, "origin/"+mr.Branch)
		}
	}
	tips := map[int]string{}
	// The forge between ticks: checks run on a branch pushed, a pull
	// request up to date and green merges, one a tick, and each is told
	// behind main or not.
	tick := func() {
		merged := false
		for i := range state.MergeRequests {
			mr := &state.MergeRequests[i]
			if mr.Merged {
				continue
			}
			tip := run("rev-parse", mr.Branch)
			switch {
			case tips[mr.ID] == "":
				tips[mr.ID] = tip
			case tips[mr.ID] != tip:
				tips[mr.ID], mr.Checks = tip, "pending"
			case mr.Checks == "pending":
				mr.Checks = "success"
			}
			_, err := runner.Git(repo, nil, "merge-base", "--is-ancestor", "main", tip)
			if !merged && err == nil && mr.Checks == "success" && mr.AutoMerge {
				run("push", "-q", "origin", tip+":refs/heads/main")
				run("reset", "-q", "--hard", "origin/main")
				mr.Merged, mr.Closed, merged = true, true, true
			}
		}
		for i := range state.MergeRequests {
			mr := &state.MergeRequests[i]
			_, err := runner.Git(repo, nil, "merge-base", "--is-ancestor", "main", run("rev-parse", mr.Branch))
			mr.Behind = !mr.Merged && err != nil
		}
	}

	tick()
	save()
	updates, summaries := 0, []string{}
	for n := 0; n < 20; n++ {
		res := Follow(FollowOptions{Repo: repo, Forge: "fake:" + file, Base: "main", Merge: "cautious"})
		summaries = append(summaries, res.Summary)
		load()
		sync()
		for _, f := range res.Findings {
			if f.Rule == "merged-from-base" {
				t.Fatalf("tick %d: the engine merged main in: %s", n+1, f.Message)
			}
			if f.Rule == "follow-failed" {
				t.Fatalf("tick %d: %s", n+1, f.Message)
			}
			if f.Rule == "merge-refused" {
				// The developer's round on it: main merged in, pushed.
				id, _ := strconv.Atoi(strings.TrimPrefix(f.Where, "#"))
				branch := fmt.Sprintf("%s%d", devmark.Branch, id-10)
				run("checkout", "-q", branch)
				run("merge", "-q", "--no-edit", "main")
				run("push", "-q", "origin", branch)
				run("checkout", "-q", "main")
				updates++
			}
		}
		tick()
		save()
		left := 0
		for _, mr := range state.MergeRequests {
			if !mr.Merged {
				left++
			}
		}
		if left == 0 {
			break
		}
	}
	for _, mr := range state.MergeRequests {
		if !mr.Merged {
			t.Fatalf("#%d not merged after 20 ticks; summaries:\n%s", mr.ID, strings.Join(summaries, "\n"))
		}
	}
	if updates != 3 {
		t.Fatalf("main merged into the pull requests %d times for 3 merges, want 3; summaries:\n%s", updates, strings.Join(summaries, "\n"))
	}
}
