package states

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner"
)

// rerunsOf reads the runs the simulated forge ran again.
func rerunsOf(t *testing.T, path string) []int64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s forge.FakeState
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s.Reruns
}

// setRuns rewrites the simulated forge's runs, and heads.
func setRuns(t *testing.T, path string, heads map[string]string, runs ...forge.Run) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s["runs"], s["heads"] = runs, heads
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The issue's Verification, whole: a failed apply run, killed by the
// quota, is run again once after the reset; failed again, the comment
// giving up is written, once, and it is never run a second time.
func TestQuotaRerunThenGivenUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(101), failedRun(101, "workline-apply.yml", 90*time.Minute))

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{101}) {
		t.Fatalf("runs run again %v, want [101]", got)
	}
	reconcileQuota(t, repo, path) // the run going again: nothing
	if got := rerunsOf(t, path); len(got) != 1 {
		t.Fatalf("runs run again %v, want once", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 101")); n != 0 {
		t.Fatalf("given up while it runs again: %d comments", n)
	}

	at := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	setRuns(t, path, nil, forge.Run{ID: 101, Name: "workline-apply.yml", Workflow: "workline-apply.yml", Status: "completed",
		Started: at, Updated: at, Branch: "feature/x", Head: "abc123", Attempt: 2})
	reconcileQuota(t, repo, path)
	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 1 {
		t.Errorf("runs run again %v after it failed again, want still once", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 101")); n != 1 {
		t.Errorf("%d comments giving up, want 1", n)
	}
	if n := quotaComments(t, path, "quota"); n != 2 {
		t.Errorf("%d comments name the quota, want 2: the re-run's and the one giving up", n)
	}
}

// A run killed by the quota whose branch's head moved is not run again:
// given up, said once on its pull request.
func TestQuotaRerunGivesUpOnAMovedHead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(7))
	at := time.Now().UTC().Add(-90 * time.Minute).Format(time.RFC3339)
	setRuns(t, path, map[string]string{"feature/x": "def456"}, forge.Run{ID: 7, Name: "x", Workflow: "workline-apply.yml",
		Status: "completed", Started: at, Updated: at, Branch: "feature/x", Head: "abc123"})

	reconcileQuota(t, repo, path)
	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Errorf("runs run again %v, want none: its head moved", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 7")); n != 1 {
		t.Errorf("%d comments giving up, want 1", n)
	}
	if n := quotaComments(t, path, forge.Marker("rerun 7")); n != 0 {
		t.Errorf("%d re-run markers, want none", n)
	}
}

// A failed run of a workflow not the line's is never touched, whenever
// it failed.
func TestQuotaRerunLeavesOtherWorkflows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(5), failedRun(5, "tests.yml", 90*time.Minute))

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Errorf("runs run again %v, want none", got)
	}
	if n := quotaComments(t, path, "workline:rerun"); n != 0 {
		t.Errorf("%d comments of the re-run, want none", n)
	}
}

// A run failed more than RerunWindow ago is no longer run again.
func TestQuotaRerunLeavesOldRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(5), failedRun(5, "workline-apply.yml", RerunWindow+time.Hour))

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Errorf("runs run again %v, want none", got)
	}
}

// The reconciler that only lists the steps due writes nothing, as
// before, unless asked the re-run (rerun=true), as the CI's is.
func TestQuotaRerunOnAListOnlyWhenAsked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(101), failedRun(101, "workline-apply.yml", 90*time.Minute))
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}}\n")

	reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "fake:" + path, Inputs: map[string]string{ReconcileInput: "list"}})
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Fatalf("a list ran %v again, want none", got)
	}
	res := reconcile(&Result{}, cfg, runner.Options{Repo: repo, Forge: "fake:" + path,
		Inputs: map[string]string{ReconcileInput: "list", RerunInput: "true"}})
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{101}) {
		t.Errorf("a list with rerun=true ran %v again, want [101]", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun 101")); n != 1 {
		t.Errorf("%d re-run markers, want 1", n)
	}
	if want := "1 run the API quota killed run again"; !strings.Contains(res.Summary, want) {
		t.Errorf("summary %q does not say %q", res.Summary, want)
	}
}

// A develop run of an issue, on the default branch, is run again though
// that branch moved since: its job checks out the head as it starts. Its
// record goes on its issue, named in the run's name.
func TestQuotaRerunOfAnIssueRunOnTheDefaultBranch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(8))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s["issues"] = []any{map[string]any{"id": 9, "title": "x", "labels": []string{}, "comments": []any{}}}
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(-90 * time.Minute).Format(time.RFC3339)
	setRuns(t, path, map[string]string{"main": "def456"}, forge.Run{ID: 8, Name: "workline develop #9", Workflow: "workline-develop.yml",
		Status: "completed", Started: at, Updated: at, Branch: "main", Head: "abc123", Attempt: 1})

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{8}) {
		t.Errorf("runs run again %v, want [8]", got)
	}
	comments, err := (&forge.Fake{Path: path}).Comments(forge.Target{Kind: "issue", ID: 9})
	if err != nil || len(comments) != 1 || !strings.Contains(comments[0], forge.Marker("rerun 8")) {
		t.Errorf("issue 9's comments %q, %v: want the re-run's record", comments, err)
	}
}

// rerun=only: the re-run alone, the CI's job apart, whose summary says it.
func TestQuotaRerunOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(101), failedRun(101, "workline-apply.yml", 90*time.Minute))
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}}\n")
	o := runner.Options{Repo: repo, Forge: "fake:" + path, Inputs: map[string]string{ReconcileInput: "list", RerunInput: "only"}}

	res := reconcile(&Result{}, cfg, o)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{101}) {
		t.Errorf("runs run again %v, want [101]", got)
	}
	if want := "reconcile: 1 run the API quota killed run again: run 101"; !strings.HasPrefix(res.Summary, want) {
		t.Errorf("summary %q, want it to start %q", res.Summary, want)
	}
	if res = reconcile(&Result{}, cfg, o); res.Summary != "reconcile: no run of the line the API quota killed to run again" {
		t.Errorf("summary %q of a second run", res.Summary)
	}
}

// setRerunRefused makes the simulated forge refuse a re-run, why given,
// or ask it again, "".
func setRerunRefused(t *testing.T, path, why string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s["rerun-refused"] = why
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A re-run the forge refused never started: it is not the one allowed.
// Its record is taken back, the run neither given up nor said failed
// again, and the next reconcile runs it again, once.
func TestQuotaRerunRefusedIsAskedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(101), failedRun(101, "workline-apply.yml", 90*time.Minute))
	setRerunRefused(t, path, "API rate limit exceeded")

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Fatalf("runs run again %v, want none: refused", got)
	}
	reconcileQuota(t, repo, path) // still refused: still not given up
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 101")); n != 0 {
		t.Fatalf("given up on a re-run that never started: %d comments", n)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-unasked 101")); n != 1 {
		t.Fatalf("%d records taken back, want 1", n)
	}

	setRerunRefused(t, path, "")
	reconcileQuota(t, repo, path)
	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{101}) {
		t.Errorf("runs run again %v, want [101]", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun 101")); n != 1 {
		t.Errorf("%d re-run markers, want 1", n)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-unasked 101")); n != 0 {
		t.Errorf("%d records taken back left, want none: it runs again", n)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 101")); n != 0 {
		t.Errorf("%d comments giving up, want none", n)
	}
}

// A run with neither issue nor pull request, a scheduled reconcile on the
// default branch, whose forge says no attempt in its record (the file
// none, as GitLab numbers no pipeline's): run again once, its first;
// failed again, given up in the summary, never run a second time.
func TestQuotaRerunOfARunWithNoTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(7))
	at := time.Now().UTC().Add(-90 * time.Minute).Format(time.RFC3339)
	setRuns(t, path, nil, forge.Run{ID: 7, Name: "workline-develop.yml", Workflow: "workline-develop.yml",
		Status: "completed", Started: at, Updated: at, Branch: "main", Head: "abc123"})
	cfg := lineConfig(t, "routing: {events: {issue: [tester, developer]}}\n")
	o := runner.Options{Repo: repo, Forge: "fake:" + path, Inputs: map[string]string{ReconcileInput: "list", RerunInput: "only"}}

	res := reconcile(&Result{}, cfg, o)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{7}) {
		t.Fatalf("runs run again %v, want [7]: %s", got, res.Summary)
	}
	at = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	setRuns(t, path, nil, forge.Run{ID: 7, Name: "workline-develop.yml", Workflow: "workline-develop.yml",
		Status: "completed", Started: at, Updated: at, Branch: "main", Head: "abc123", Attempt: 2})
	res = reconcile(&Result{}, cfg, o)
	if got := rerunsOf(t, path); len(got) != 1 {
		t.Errorf("runs run again %v after it failed again, want still once", got)
	}
	if !strings.Contains(res.Summary, "given up: run 7 (workline-develop.yml) failed again after a re-run") {
		t.Errorf("summary %q: want run 7 given up", res.Summary)
	}
}

// A budget read already, the forge saying no limit: no run is taken for
// one the quota killed, so none is listed, at no call to the forge.
func TestQuotaRerunReadsNoRunsWithNoQuotaSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	quotaForge(t, path, 900, 3000, quotaSaid(101), failedRun(101, "workline-apply.yml", 90*time.Minute))
	reads := forge.ReadsLog(path)
	if err := os.WriteFile(reads, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &forge.Fake{Path: path}
	res := &Result{}
	if said := quotaReruns(res, f, f, time.Now(), &forge.Budget{}); said != "" || len(res.Findings) != 0 {
		t.Errorf("said %q, findings %+v: want nothing", said, res.Findings)
	}
	if data, err := os.ReadFile(reads); err != nil || len(data) != 0 {
		t.Errorf("%d reads of the forge, %v: want none", len(data), err)
	}
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Errorf("runs run again %v, want none", got)
	}
}

// An apply run, on the default branch and named after no issue nor pull
// request (as run 46382508967 was), is the pull request's the forge says
// it is for, its triggering run's: its re-run is recorded there, and its
// giving up said there, once.
func TestQuotaRerunOfAnApplyRunOnItsPullRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(46382508967))
	at := time.Now().UTC().Add(-90 * time.Minute).Format(time.RFC3339)
	apply := forge.Run{ID: 46382508967, Name: "feat: x", Workflow: "workline-apply.yml", Status: "completed",
		Started: at, Updated: at, Branch: "main", Head: "fed987", Attempt: 1, PullRequest: 3, Event: "workflow_run"}
	setRuns(t, path, map[string]string{"main": "aaa111"}, apply)

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); !slices.Equal(got, []int64{46382508967}) {
		t.Fatalf("runs run again %v, want the apply run", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun 46382508967")); n != 1 {
		t.Fatalf("%d re-run records on pull request 3, want 1", n)
	}
	apply.Attempt, apply.Updated = 2, time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	setRuns(t, path, map[string]string{"main": "aaa111"}, apply)
	reconcileQuota(t, repo, path)
	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 1 {
		t.Errorf("runs run again %v, want the apply run once", got)
	}
	if n := quotaComments(t, path, forge.Marker("rerun-gave-up 46382508967")); n != 1 {
		t.Errorf("%d comments giving up on pull request 3, want 1", n)
	}
}

// A line run that failed hours before the quota window just over, for
// whatever reason, is left alone though within RerunWindow: only a run
// ended in the windows just over is taken for one the quota killed.
func TestQuotaRerunLeavesAnOldFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	repo := quotaForge(t, path, 900, 3000, quotaSaid(7), failedRun(7, "workline-develop.yml", 5*time.Hour))

	reconcileQuota(t, repo, path)
	if got := rerunsOf(t, path); len(got) != 0 {
		t.Errorf("runs run again %v, want none: it failed long before the quota ran out", got)
	}
	if n := quotaComments(t, path, "workline:rerun"); n != 0 {
		t.Errorf("%d comments of the re-run, want none", n)
	}
}

// quotaSaid: the failed jobs of each run, by id, say the quota refused
// them (forge.FakeState.Failures, as quotaForge takes it).
func quotaSaid(ids ...int64) map[string][]string {
	said := map[string][]string{}
	for _, id := range ids {
		said[strconv.FormatInt(id, 10)] = []string{quotaText}
	}
	return said
}

// setFailures writes what the simulated forge's failed runs' jobs said,
// by run id (forge.FakeState.Failures).
func setFailures(t *testing.T, path string, said map[int64][]string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s["failures"] = said
	if data, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Hours follow each other: a develop or apply run that failed for
// another reason ends, an hour later, in an hour over, the budget not
// low. Its failed jobs naming no quota, it is left alone, whenever in
// the 1 to 3 h before the reset it ended (the reset 50 min away); one
// whose job says the quota refused it is run again.
func TestQuotaRerunLeavesAnOtherFailureOfAnHourOver(t *testing.T) {
	for _, ago := range []time.Duration{15 * time.Minute, 90 * time.Minute, 125 * time.Minute} {
		path := filepath.Join(t.TempDir(), "forge.json")
		repo := quotaForge(t, path, 900, 3000, nil,
			failedRun(101, "workline-develop.yml", ago), failedRun(102, "workline-apply.yml", ago), failedRun(103, "workline-apply.yml", ago))
		setFailures(t, path, map[int64][]string{
			101: {"Process completed with exit code 1.", "the agent stopped: its turns spent"},
			102: {"Process completed with exit code 1."},
			103: {"Process completed with exit code 1.", "gh: API rate limit exceeded for installation ID 1. (HTTP 403)"},
		})

		reconcileQuota(t, repo, path)
		reconcileQuota(t, repo, path)
		if got := rerunsOf(t, path); !slices.Equal(got, []int64{103}) {
			t.Errorf("ended %s ago: runs run again %v, want [103] alone, the one its job says the quota refused", ago, got)
		}
		for _, id := range []string{"101", "102"} {
			if n := quotaComments(t, path, "workline:rerun "+id); n != 0 {
				t.Errorf("ended %s ago: %d comments of the re-run on run %s, failed for another reason", ago, n, id)
			}
			if n := quotaComments(t, path, "workline:rerun-gave-up "+id); n != 0 {
				t.Errorf("ended %s ago: %d comments giving up on run %s, failed for another reason", ago, n, id)
			}
		}
	}
}
