package forge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The simulated forge's re-run, a conformance case: it lists the line's
// failed runs only, within the window; a re-run queues the run, no
// longer listed failed; a branch's head is what its file says.
func TestFakeReruns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	at := func(ago time.Duration) string { return time.Now().UTC().Add(-ago).Format(time.RFC3339) }
	writeFake(t, path, FakeState{
		Runs: []Run{
			{ID: 1, Workflow: "workline-apply.yml", Status: "completed", Started: at(time.Hour), Updated: at(time.Hour)},
			{ID: 2, Workflow: "workline-develop.yml", Status: "completed", Success: true, Started: at(time.Hour)},
			{ID: 3, Workflow: "tests.yml", Status: "completed", Started: at(time.Hour)},
			{ID: 4, Workflow: "workline-develop.yml", Status: "in_progress", Started: at(time.Hour)},
			{ID: 5, Workflow: "workline-develop.yml", Status: "completed", Started: at(30 * time.Hour), Updated: at(30 * time.Hour)},
		},
		Heads: map[string]string{"feature/x": "abc"},
	})
	f := &Fake{Path: path}
	var _ Reruns = f
	runs, err := f.FailedRuns(time.Now().Add(-24 * time.Hour))
	if err != nil || len(runs) != 1 || runs[0].ID != 1 || runs[0].Attempt != 1 {
		t.Fatalf("failed runs %+v, %v: want run 1 alone, its first attempt though the file says none", runs, err)
	}
	if err := f.Rerun(1); err != nil {
		t.Fatal(err)
	}
	if runs, _ := f.FailedRuns(time.Now().Add(-24 * time.Hour)); len(runs) != 0 {
		t.Errorf("failed runs %+v after the re-run, want none: it is queued", runs)
	}
	if err := f.Rerun(9); err == nil {
		t.Error("a re-run of no run: no error")
	}
	if h, err := f.BranchHead("feature/x"); err != nil || h != "abc" {
		t.Errorf("head %q, %v; want abc", h, err)
	}
	if h, err := f.BranchHead("gone"); err != nil || h != "" {
		t.Errorf("head of no branch %q, %v; want none", h, err)
	}
}

func writeFake(t *testing.T, path string, s FakeState) {
	t.Helper()
	if err := (&Fake{Path: path}).save(&s); err != nil {
		t.Fatal(err)
	}
}

// GitHub: the failed runs of the line's workflows, each listed by its
// file, with their id, branch, head and attempt; a re-run of the failed
// jobs is one POST; a branch's head read.
func TestGitHubReruns(t *testing.T) {
	ended := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	calls := fakeGH(t, `case "$*" in
*workflows/workline-apply.yml/runs\?status=failure\&per_page=100*) printf 'HTTP/2.0 200 OK\r\n\r\n'
  echo '{"name":"x","workflow":"workline-apply.yml","status":"completed","success":false,"started":"`+ended+`","updated":"`+ended+`","id":46382508967,"branch":"feature/x","head":"abc","attempt":1}' ;;
*workflows/*) printf 'HTTP/2.0 200 OK\r\n\r\n' ;;
*branches/feature%2Fx*) echo abc ;;
*branches/*) echo '{"message":"Not Found"}' >&2; echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
esac
`)
	g := &github{repo: t.TempDir()}
	runs, err := g.FailedRuns(time.Now().Add(-24 * time.Hour))
	if err != nil || len(runs) != 1 || runs[0].ID != 46382508967 || runs[0].Branch != "feature/x" || runs[0].Head != "abc" || runs[0].Attempt != 1 {
		t.Fatalf("failed runs %+v, %v", runs, err)
	}
	if err := g.Rerun(46382508967); err != nil {
		t.Fatal(err)
	}
	if h, err := g.BranchHead("feature/x"); err != nil || h != "abc" {
		t.Errorf("head %q, %v", h, err)
	}
	if h, err := g.BranchHead("gone"); err != nil || h != "" {
		t.Errorf("head of a branch gone %q, %v; want none", h, err)
	}
	sent := strings.Join(callsIn(t, calls), "\n")
	for _, wf := range LineWorkflows {
		if !strings.Contains(sent, "workflows/"+wf+"/runs?status=failure&per_page=100&page=1") {
			t.Errorf("calls %q: %s's failed runs not listed", sent, wf)
		}
	}
	if !strings.Contains(sent, "-X POST repos/{owner}/{repo}/actions/runs/46382508967/rerun-failed-jobs") {
		t.Errorf("calls %q: no re-run of the failed jobs", sent)
	}
}

// GitLab: a failed pipeline is the line's when its failed jobs all are;
// its attempt, which GitLab numbers not, its jobs' tries: 1, or 2 once
// retried and failed again; its re-run retries those jobs, the latest
// try of each; the budget is read from the RateLimit-* headers.
func TestGitLabReruns(t *testing.T) {
	ended := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	reset := time.Now().Add(20 * time.Minute).Unix()
	var retried []string
	reply := func(w http.ResponseWriter, body any) {
		var err error
		if s, ok := body.(string); ok {
			_, err = w.Write([]byte(s))
		} else {
			err = json.NewEncoder(w).Encode(body)
		}
		if err != nil {
			t.Errorf("the fake GitLab's reply unwritten: %v", err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj")
		switch {
		case r.URL.Path == "/api/v4/version":
			w.Header().Set("RateLimit-Limit", "2000")
			w.Header().Set("RateLimit-Remaining", "1500")
			w.Header().Set("RateLimit-Reset", strconv.FormatInt(reset, 10))
			reply(w, `{"version":"18.0"}`)
		case p == "/pipelines" && r.URL.Query().Get("status") == "failed":
			reply(w, []map[string]any{
				{"id": 10, "ref": "feature/x", "sha": "abc", "created_at": ended, "updated_at": ended},
				{"id": 11, "ref": "feature/y", "sha": "def", "created_at": ended, "updated_at": ended},
				{"id": 12, "ref": "main", "sha": "fed", "created_at": ended, "updated_at": ended},
			})
		case strings.HasPrefix(p, "/pipelines/") && r.URL.Query().Get("include_retried") != "true":
			t.Errorf("%s: the jobs listed without the retried ones, the pipeline's attempt unknown", r.URL)
			http.Error(w, `{"message":"400 Bad Request"}`, http.StatusBadRequest)
		case p == "/pipelines/10/jobs":
			reply(w, []map[string]any{{"id": 100, "name": "workline:apply", "status": "failed", "finished_at": ended}})
		case p == "/pipelines/11/jobs":
			reply(w, []map[string]any{{"id": 110, "name": "test", "status": "failed", "finished_at": ended},
				{"id": 111, "name": "workline:apply", "status": "failed", "finished_at": ended}})
		case p == "/pipelines/12/jobs":
			reply(w, []map[string]any{{"id": 120, "name": "workline:reconcile", "status": "failed", "retried": true, "finished_at": ended},
				{"id": 121, "name": "workline:reconcile", "status": "failed", "finished_at": ended}})
		case strings.HasSuffix(p, "/retry") && r.Method == http.MethodPost:
			retried = append(retried, p)
			reply(w, `{}`)
		case p == "/repository/branches/feature%2Fx":
			reply(w, `{"commit":{"id":"abc"}}`)
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	g := &gitlab{repo: t.TempDir()}
	runs, err := g.FailedRuns(time.Now().Add(-24 * time.Hour))
	if err != nil || len(runs) != 2 || runs[0].ID != 10 || runs[0].Workflow != "workline:apply" || runs[0].Branch != "feature/x" || runs[0].Head != "abc" || runs[0].Attempt != 1 {
		t.Fatalf("failed runs %+v, %v: want pipeline 10, its first attempt, and 12; 11 holding the project's own job", runs, err)
	}
	if runs[1].ID != 12 || runs[1].Workflow != "workline:reconcile" || runs[1].Attempt != 2 {
		t.Errorf("pipeline %+v: want 12, its second attempt, its job retried and failed again", runs[1])
	}
	if err := g.Rerun(10); err != nil || !slices.Equal(retried, []string{"/jobs/100/retry"}) {
		t.Errorf("retried %v, %v; want job 100", retried, err)
	}
	retried = nil
	if err := g.Rerun(12); err != nil || !slices.Equal(retried, []string{"/jobs/121/retry"}) {
		t.Errorf("retried %v, %v; want job 121, the latest try, not the retried 120", retried, err)
	}
	if h, err := g.BranchHead("feature/x"); err != nil || h != "abc" {
		t.Errorf("head %q, %v", h, err)
	}
	if h, err := g.BranchHead("gone"); err != nil || h != "" {
		t.Errorf("head of a branch gone %q, %v", h, err)
	}
	b, ok, err := QuotaOf(g)
	if err != nil || !ok || b.Limit != 2000 || b.Remaining != 1500 || b.Reset.Unix() != reset || b.Low() {
		t.Errorf("budget %+v, %v, %v", b, ok, err)
	}
}

// GitHub: an apply run a workflow_run started, on the default branch,
// names no pull request; its pull request is the one of the run of
// ApplyTriggers that ended last before the apply was created, within
// triggerLag: read in one listing of the pull requests' runs, the latest
// such, not one that ended after the apply started nor long before it.
func TestGitHubApplyRunsPullRequest(t *testing.T) {
	ago := func(d time.Duration) string { return time.Now().UTC().Add(-d).Format(time.RFC3339) }
	run := func(wf string, pr int, ended string) string {
		return fmt.Sprintf(`{"name":"feat","workflow":"%s","status":"completed","success":true,"started":"%s","updated":"%s","pull-request":%d,"event":"pull_request"}`,
			wf, ago(3*time.Hour), ended, pr)
	}
	calls := fakeGH(t, `case "$*" in
*workflows/workline-apply.yml/runs\?status=failure*) printf 'HTTP/2.0 200 OK\r\n\r\n'
  echo '{"name":"feat: x","workflow":"workline-apply.yml","status":"completed","success":false,"started":"`+ago(85*time.Minute)+`","updated":"`+ago(80*time.Minute)+`","id":46382508967,"branch":"main","head":"fed","attempt":1,"event":"workflow_run","created":"`+ago(90*time.Minute)+`"}'
  echo '{"name":"workline apply","workflow":"workline-apply.yml","status":"completed","success":false,"started":"`+ago(time.Hour)+`","updated":"`+ago(time.Hour)+`","id":5,"branch":"main","head":"fed","attempt":1,"event":"push","created":"`+ago(time.Hour)+`"}' ;;
*workflows/*) printf 'HTTP/2.0 200 OK\r\n\r\n' ;;
*actions/runs\?event=pull_request\&status=completed*) printf 'HTTP/2.0 200 OK\r\n\r\n'
  echo '`+run("workline.yml", 7, ago(120*time.Minute))+`'
  echo '`+run("workline.yml", 3, ago(91*time.Minute))+`'
  echo '`+run("tests.yml", 8, ago(90*time.Minute+30*time.Second))+`'
  echo '`+run("workline-warn.yml", 9, ago(89*time.Minute))+`' ;;
esac
`)
	runs, err := (&github{repo: t.TempDir()}).FailedRuns(time.Now().Add(-24 * time.Hour))
	if err != nil || len(runs) != 2 {
		t.Fatalf("failed runs %+v, %v", runs, err)
	}
	if runs[0].PullRequest != 3 {
		t.Errorf("the apply run's pull request %d, want 3: its triggering run's, the line's that ended last before it", runs[0].PullRequest)
	}
	if runs[1].PullRequest != 0 {
		t.Errorf("an apply run of a push, pull request %d, want none", runs[1].PullRequest)
	}
	n := 0
	for _, c := range callsIn(t, calls) {
		if strings.Contains(c, "event=pull_request") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d listings of the pull requests' runs, want 1", n)
	}
}

// GitHub: no apply run of a workflow_run, no listing of the pull
// requests' runs: the re-run spends no call on it.
func TestGitHubNoApplyRunNoTriggerRead(t *testing.T) {
	calls := fakeGH(t, `printf 'HTTP/2.0 200 OK\r\n\r\n'
`)
	if _, err := (&github{repo: t.TempDir()}).FailedRuns(time.Now().Add(-24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, c := range callsIn(t, calls) {
		if strings.Contains(c, "event=pull_request") {
			t.Errorf("call %q: the pull requests' runs listed with no apply run to name", c)
		}
	}
}

// GitLab: a merge request pipeline's ref names its merge request.
func TestGitLabMergeRequestOfARef(t *testing.T) {
	for ref, want := range map[string]int{"refs/merge-requests/12/head": 12, "refs/merge-requests/4/merge": 4, "main": 0, "refs/merge-requests/x/head": 0} {
		if got := mergeRequestOf(ref); got != want {
			t.Errorf("mergeRequestOf(%q) = %d, want %d", ref, got, want)
		}
	}
}

// The simulated forge reads a run's times written as a duration from now,
// as a conformance case written once says when its run ended.
func TestFakeFailedRunsEndedAgo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	writeFake(t, path, FakeState{Runs: []Run{
		{ID: 1, Workflow: "workline-apply.yml", Status: "completed", Started: "-95m", Updated: "-90m", PullRequest: 3},
		{ID: 2, Workflow: "workline-apply.yml", Status: "completed", Started: "-30h", Updated: "-30h"},
	}})
	runs, err := (&Fake{Path: path}).FailedRuns(time.Now().Add(-24 * time.Hour))
	if err != nil || len(runs) != 1 || runs[0].ID != 1 || runs[0].PullRequest != 3 {
		t.Fatalf("failed runs %+v, %v: want run 1 alone, its pull request 3", runs, err)
	}
	if ago := time.Since(runs[0].Ended()); ago < 89*time.Minute || ago > 91*time.Minute {
		t.Errorf("run 1 ended %v ago, want 90 minutes", ago)
	}
}

// Why a run failed, a conformance case on each forge: killed by the
// quota when one of its failed jobs says it (NamesQuota); any other
// failure is not the quota's.
func TestNamesQuota(t *testing.T) {
	for text, want := range map[string]bool{
		"gh: API rate limit exceeded for installation ID 1. (HTTP 403)": true,
		"You have exceeded a secondary rate limit":                      true,
		"GitLab GET /projects: 429 Too Many Requests Retry later":       true,
		"Process completed with exit code 1.":                           false,
		"the agent stopped: its turns spent":                            false,
	} {
		if got := NamesQuota(text); got != want {
			t.Errorf("NamesQuota(%q) = %v, want %v", text, got, want)
		}
	}
}

// The simulated forge says what its file says of a run's failed jobs; a
// run it says nothing of named no quota.
func TestFakeQuotaKilled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	writeFake(t, path, FakeState{Failures: map[int64][]string{
		1: {"Process completed with exit code 1.", "API rate limit exceeded"},
		2: {"Process completed with exit code 1."},
	}})
	f := &Fake{Path: path}
	for id, want := range map[int64]bool{1: true, 2: false, 3: false} {
		if got, err := f.QuotaKilled(Run{ID: id}); err != nil || got != want {
			t.Errorf("run %d: killed by the quota %v, %v; want %v", id, got, err, want)
		}
	}
}

// GitHub: the failed jobs of the run's attempt, the annotations of each,
// then its log: one naming the quota, the run was refused for it.
func TestGitHubQuotaKilled(t *testing.T) {
	calls := fakeGH(t, `case "$*" in
*runs/1/attempts/2/jobs*) printf '11\n12\n' ;;
*runs/2/attempts/1/jobs*) printf '21\n' ;;
*runs/3/attempts/1/jobs*) printf '31\n' ;;
*check-runs/12/annotations*) echo 'gh: API rate limit exceeded for installation ID 1. (HTTP 403)' ;;
*check-runs/*/annotations*) echo 'Process completed with exit code 1.' ;;
*jobs/31/logs*) printf 'step\nHTTP 403: API rate limit exceeded for installation ID 1.\n' ;;
*jobs/*/logs*) printf 'step\nthe agent stopped\n' ;;
esac
`)
	g := &github{repo: t.TempDir()}
	for _, c := range []struct {
		run  Run
		want bool
	}{{Run{ID: 1, Attempt: 2}, true}, {Run{ID: 2}, false}, {Run{ID: 3, Attempt: 1}, true}} {
		if got, err := g.QuotaKilled(c.run); err != nil || got != c.want {
			t.Errorf("run %d: killed by the quota %v, %v; want %v", c.run.ID, got, err, c.want)
		}
	}
	sent := strings.Join(callsIn(t, calls), "\n")
	if !strings.Contains(sent, `.jobs[] | select(.conclusion == "failure") | .id`) {
		t.Errorf("calls %q: the failed jobs not read", sent)
	}
	for _, c := range callsIn(t, calls) {
		if (strings.Contains(c, "/jobs?") || strings.Contains(c, "/annotations")) && !strings.Contains(c, "--paginate") {
			t.Errorf("call %q: a list read without every page", c)
		}
	}
}

// GitLab: the log (trace) of each of the pipeline's failed line jobs,
// its latest try: one naming the quota, the pipeline was refused for it.
func TestGitLabQuotaKilled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch p := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/group%2Fproj"); p {
		case "/pipelines/10/jobs":
			body = `[{"id":100,"name":"workline:apply","status":"failed","retried":true},{"id":101,"name":"workline:apply","status":"failed"}]`
		case "/pipelines/11/jobs":
			body = `[{"id":110,"name":"workline:develop:propose","status":"failed"}]`
		case "/jobs/100/trace":
			body = "the agent stopped\n" // an older try: not read
		case "/jobs/101/trace":
			body = "workline: GitLab GET /projects/1/issues: 429 Too Many Requests Retry later\n"
		case "/jobs/110/trace":
			body = "the agent stopped: its turns spent\n"
		default:
			http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
			return
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("the fake GitLab's reply unwritten: %v", err)
		}
	}))
	defer srv.Close()
	t.Setenv("CI_API_V4_URL", srv.URL+"/api/v4")
	t.Setenv("CI_PROJECT_ID", "")
	t.Setenv("CI_PROJECT_PATH", "group/proj")
	t.Setenv("GITLAB_TOKEN", "secret")
	g := &gitlab{repo: t.TempDir()}
	for id, want := range map[int64]bool{10: true, 11: false} {
		if got, err := g.QuotaKilled(Run{ID: id}); err != nil || got != want {
			t.Errorf("pipeline %d: killed by the quota %v, %v; want %v", id, got, err, want)
		}
	}
}
