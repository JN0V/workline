package states

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// quotaText is what GitHub's refusal reads in the failed jobs'
// annotations or logs: the sign of a run the job token's quota killed.
const quotaText = "API rate limit exceeded"

// quotaForge writes a simulated forge holding one pull request (#3, branch
// feature/x), the given runs, the text of each run's failed jobs
// (failures, by run id), and a budget with `remaining` of 1000 calls
// left, its reset `resetIn` seconds away. It returns the repository to
// reconcile; the forge file is at path.
func quotaForge(t *testing.T, path string, remaining, resetIn int, failures map[string][]string, runs ...map[string]any) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	state := map[string]any{
		"issues":         []any{},
		"merge-requests": []any{map[string]any{"id": 3, "branch": "feature/x", "title": "feat: x", "labels": []string{}, "comments": []any{}}},
		"budget":         map[string]any{"remaining": remaining, "limit": 1000, "reset-in": resetIn},
		"runs":           runs,
		"failures":       failures,
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// failedRun is a completed, failed run of workflow, ended `ago` ago, on
// the pull request's branch.
func failedRun(id int, workflow string, ago time.Duration) map[string]any {
	at := time.Now().UTC().Add(-ago).Format(time.RFC3339)
	return map[string]any{"id": id, "name": workflow, "workflow": workflow, "status": "completed", "success": false,
		"started": at, "updated": at, "branch": "feature/x", "head": "abc123"}
}

// quotaComments counts the comments of the pull request holding text.
func quotaComments(t *testing.T, path, text string) int {
	t.Helper()
	comments, err := (&forge.Fake{Path: path}).Comments(forge.Target{Kind: "merge-request", ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range comments {
		if strings.Contains(c, text) {
			n++
		}
	}
	return n
}

func reconcileQuota(t *testing.T, repo, path string) {
	t.Helper()
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}}\n")
	reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "fake:" + path})
}

// Run again once, after the reset:
// Given an apply run that failed because GitHub refused it for the quota
// (its failed jobs say "API rate limit exceeded"; it ended before the
// current quota window, and the budget is not low),
// When the reconciler runs, and runs again,
// Then it runs its failed jobs again, once: the one marker comment
// `<!-- workline:rerun 101 -->` is on its pull request, never a second.
func TestReconcileRerunsQuotaFailedRunOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, map[string][]string{"101": {quotaText}},
		failedRun(101, "workline-apply.yml", 90*time.Minute))
	marker := forge.Marker("rerun 101")

	reconcileQuota(t, repo, path)
	if n := quotaComments(t, path, marker); n != 1 {
		t.Fatalf("%d comments hold %s after the first reconcile, want 1", n, marker)
	}
	reconcileQuota(t, repo, path)
	if n := quotaComments(t, path, marker); n != 1 {
		t.Errorf("%d comments hold %s after the second reconcile, want still 1: a run is run again once", n, marker)
	}
}

// Not before the reset:
// Given such a run (its failed jobs say the quota refused it) and the
// quota not yet reset (the budget low, its reset 50 minutes away),
// When the reconciler runs,
// Then it waits for the reset: no run again, no marker; once the quota is
// back, the next reconcile runs it again.
func TestReconcileWaitsForTheQuotaReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	run := failedRun(101, "workline-apply.yml", 90*time.Minute)
	failures := map[string][]string{"101": {quotaText}}
	repo := quotaForge(t, path, 5, 3000, failures, run)
	marker := forge.Marker("rerun 101")

	reconcileQuota(t, repo, path)
	if n := quotaComments(t, path, marker); n != 0 {
		t.Fatalf("%d comments hold %s before the reset, want none", n, marker)
	}
	quotaForge(t, path, 900, 3000, failures, run) // the reset has come
	reconcileQuota(t, repo, path)
	if n := quotaComments(t, path, marker); n != 1 {
		t.Errorf("%d comments hold %s after the reset, want 1", n, marker)
	}
}

// Said when given up:
// Given a run that failed for the quota again after its one re-run (its
// failed jobs say the quota refused it, its marker is on the pull
// request, and it failed again in the current window),
// When the reconciler gives up on it,
// Then a comment on its pull request says so and names the quota, written
// once, with the marker `<!-- workline:rerun-gave-up 101 -->`.
func TestReconcileSaysWhenItGivesUpOnAQuotaFailedRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, map[string][]string{"101": {quotaText}},
		failedRun(101, "workline-apply.yml", 5*time.Minute))
	target := forge.Target{Kind: "merge-request", ID: 3}
	if err := (&forge.Fake{Path: path}).Comment(target, "the failed jobs are run again", forge.Marker("rerun 101")); err != nil {
		t.Fatal(err)
	}
	gaveUp := forge.Marker("rerun-gave-up 101")

	reconcileQuota(t, repo, path)
	reconcileQuota(t, repo, path)
	comments, err := (&forge.Fake{Path: path}).Comments(target)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range comments {
		if !strings.Contains(c, gaveUp) {
			continue
		}
		n++
		if !strings.Contains(strings.ToLower(c), "quota") {
			t.Errorf("the comment giving up does not name the quota: %q", c)
		}
	}
	if n != 1 {
		t.Errorf("%d comments hold %s, want exactly 1", n, gaveUp)
	}
}

// Other failures left alone:
// Given a develop run that failed for another reason (its failed jobs
// say a test failed, not the quota; it ended inside the current quota
// window),
// When the reconciler runs,
// Then it does not run it again: no marker, no comment giving up.
func TestReconcileLeavesOtherFailuresAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, map[string][]string{"101": {"--- FAIL: TestSomething (0.01s)"}},
		failedRun(101, "workline-develop.yml", 5*time.Minute))

	reconcileQuota(t, repo, path)
	if n := quotaComments(t, path, "workline:rerun"); n != 0 {
		t.Errorf("%d comments of the re-run on a run that failed for another reason, want none", n)
	}
}
