package forge

// The line's own CI runs that failed, run again once by the reconciler
// when the forge's API quota killed them (#2511): listed, their failed
// jobs run again, and the head of their branch read, to tell a run whose
// head moved.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Reruns is a forge that lists the line's own failed CI runs and runs
// their failed jobs again: GitHub, GitLab and the simulated forge. The
// comments the reconciler keeps its record in are the Backlog's.
type Reruns interface {
	// FailedRuns lists the completed, failed runs of the line's own
	// workflows (LineWorkflows; on GitLab, the pipelines whose failed
	// jobs are all the line's, LineJobs) that ended at since or after.
	FailedRuns(since time.Time) ([]Run, error)
	// Rerun runs the failed jobs of run id again.
	Rerun(id int64) error
	// BranchHead is the commit branch's head is at; "" when the forge
	// keeps no such branch.
	BranchHead(branch string) (string, error)
	// QuotaKilled says whether failed run r was refused for the forge's
	// API quota, as its failed jobs say it (NamesQuota): GitHub, their
	// annotations, else their logs; GitLab, which keeps no annotation,
	// their logs (traces). Any other failure is not the quota's.
	QuotaKilled(r Run) (bool, error)
}

// quotaWords are what a call refused for the forge's API quota says, in
// lower case: GitHub's primary and secondary rate limits (`gh`'s "API
// rate limit exceeded"), an HTTP 429, GitLab's.
var quotaWords = []string{"rate limit exceeded", "secondary rate limit", "429 too many requests", "(http 429)"}

// NamesQuota says whether a failed job's text, an annotation or its log,
// names the forge's API quota (quotaWords). Text a job prints can say
// it unasked (#2489): such a run is run again once, no more.
func NamesQuota(text string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(quotaWords, func(w string) bool { return strings.Contains(text, w) })
}

var _ = []Reruns{&github{}, &gitlab{}, &Fake{}}

// LineWorkflows are the files of the line's own GitHub workflows whose
// failed runs the reconciler may run again: the apply, and the develop
// one, which also runs the reconciler (defaults/ci/github/). A failed run
// of any other workflow is never touched.
var LineWorkflows = []string{"workline-apply.yml", "workline-develop.yml"}

// LineJobs are the line's own GitLab jobs whose failure the reconciler
// may run again, the same steps' (defaults/ci/gitlab/workline.gitlab-ci.yml).
var LineJobs = []string{"workline:apply", "workline:issue", "workline:reconcile", "workline:develop:propose", "workline:develop:apply"}

// Ended is when a run ended, as the forge gives it: its last update, or
// its start when it says none; zero when unread.
func (r Run) Ended() time.Time {
	at := r.Updated
	if at == "" {
		at = r.Started
	}
	t, _ := time.Parse(time.RFC3339, at)
	return t
}

// QuotaOf reads f's API budget for the re-run: Budgeted's where the forge
// says it at no cost; GitLab's from the RateLimit-* headers of one call.
// ok false: the forge does not say.
func QuotaOf(f any) (b Budget, ok bool, err error) {
	if q, is := f.(interface{ quota() (Budget, error) }); is {
		b, err = q.quota()
		return b, err == nil && b.Limit > 0, err
	}
	if bf, is := f.(Budgeted); is {
		b, err = bf.Budget()
		return b, err == nil && b.Limit > 0, err
	}
	return Budget{}, false, nil
}

// FailedRuns: the file's completed, failed runs of LineWorkflows ended
// at since or after; one whose attempt the file says not, its first, as
// a forge says each run's.
func (f *Fake) FailedRuns(since time.Time) ([]Run, error) {
	all, err := f.runs()
	all = slices.Clone(all)
	for i := range all {
		all[i].Started, all[i].Updated = fakeAgo(all[i].Started), fakeAgo(all[i].Updated)
	}
	all = slices.DeleteFunc(all, func(r Run) bool {
		return r.Going() || r.Success || !slices.Contains(LineWorkflows, r.Workflow) || r.Ended().Before(since)
	})
	for i := range all {
		all[i].Attempt = max(all[i].Attempt, 1)
	}
	return all, err
}

// fakeAgo reads a time of the simulated forge's file written as a Go
// duration from now ("-90m"), as a case written once says a run ended an
// hour and a half before it runs; any other text as it is.
func fakeAgo(at string) string {
	if d, err := time.ParseDuration(at); err == nil {
		return time.Now().Add(d).UTC().Format(time.RFC3339)
	}
	return at
}

// Rerun queues run id again, as a forge does, and records it.
func (f *Fake) Rerun(id int64) error {
	return f.write(func(s *FakeState) error {
		if s.RerunRefused != "" {
			return fmt.Errorf("%w: %s", errForbidden, s.RerunRefused)
		}
		for i := range s.Runs {
			if s.Runs[i].ID == id {
				s.Runs[i].Status, s.Runs[i].Updated = "queued", time.Now().UTC().Format(time.RFC3339)
				s.Runs[i].Attempt = max(s.Runs[i].Attempt, 1) + 1
				s.Reruns = append(s.Reruns, id)
				return nil
			}
		}
		return fmt.Errorf("%w: no run %d", errNotFound, id)
	})
}

// BranchHead: the file's head of branch (Heads); "" when it says none.
func (f *Fake) BranchHead(branch string) (string, error) {
	s, err := f.load()
	if err != nil {
		return "", err
	}
	return s.Heads[branch], nil
}

// QuotaKilled: what the file says of run r's failed jobs (Failures, by
// run id): killed by the quota when a line names it (NamesQuota). A run
// it says nothing of was, as the cases written before the reconciler
// read it say: they set a run killed by the quota by its end alone.
func (f *Fake) QuotaKilled(r Run) (bool, error) {
	s, err := f.load()
	if err != nil {
		return false, err
	}
	said, ok := s.Failures[r.ID]
	if !ok {
		return true, nil
	}
	return slices.ContainsFunc(said, NamesQuota), nil
}

// FailedRuns reads the failed runs of each of LineWorkflows created since
// the hour before since, and keeps those ended at since or after.
func (g *github) FailedRuns(since time.Time) ([]Run, error) {
	var all []Run
	for _, wf := range LineWorkflows {
		runs, err := g.runs(fmt.Sprintf("repos/{owner}/{repo}/actions/workflows/%s/runs?status=failure", url.PathEscape(wf)), since, "")
		if err != nil {
			return nil, err
		}
		all = append(all, runs...)
	}
	all = slices.DeleteFunc(all, func(r Run) bool {
		return r.Going() || r.Success || r.Ended().Before(since)
	})
	return all, g.triggers(all)
}

// ApplyTriggers are the workflows whose end starts the apply
// (workline-apply.yml's workflow_run): a pull request's own runs.
var ApplyTriggers = []string{"workline.yml", "workline-warn.yml"}

// triggerLag is how long after the run it follows an apply run is
// created at most: GitHub starts a workflow_run within seconds.
const triggerLag = 10 * time.Minute

// triggerLookBack is how long before the apply its triggering run may
// have started: a pull request's run, waiting for a runner and its
// agents, lasts some hours at most.
const triggerLookBack = 6 * time.Hour

// triggers fills the pull request of each apply run a workflow_run
// started, on the default branch, so named after no pull request: GitHub
// says none of it, nor the run that started it. That run is the
// pull request's own (ApplyTriggers) that ended last at the apply's
// creation or before, within triggerLag. One listing for them all, and
// none when no apply run needs it.
func (g *github) triggers(runs []Run) error {
	var first time.Time
	for _, r := range runs {
		if c := needsTrigger(r); !c.IsZero() && (first.IsZero() || c.Before(first)) {
			first = c
		}
	}
	if first.IsZero() {
		return nil
	}
	ended, err := g.runs("repos/{owner}/{repo}/actions/runs?event=pull_request&status=completed", first.Add(-triggerLookBack), "")
	if err != nil {
		return fmt.Errorf("the pull requests' runs an apply followed unread: %w", err)
	}
	for i, r := range runs {
		if c := needsTrigger(r); !c.IsZero() {
			runs[i].PullRequest = triggerOf(c, ended)
		}
	}
	return nil
}

// needsTrigger is when apply run r was created, when it needs its
// triggering run to name its pull request; zero when not.
func needsTrigger(r Run) time.Time {
	if r.Workflow != "workline-apply.yml" || r.Event != "workflow_run" || r.PullRequest != 0 {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, cmp.Or(r.Created, r.Started))
	return t
}

// triggerOf is the pull request of the run of ApplyTriggers, for a pull
// request, that ended last at created or before, within triggerLag; 0
// when none.
func triggerOf(created time.Time, ended []Run) int {
	pr, last := 0, time.Time{}
	for _, t := range ended {
		end := t.Ended()
		if t.PullRequest == 0 || !slices.Contains(ApplyTriggers, t.Workflow) || end.After(created) || end.Before(created.Add(-triggerLag)) {
			continue
		}
		if end.After(last) {
			pr, last = t.PullRequest, end
		}
	}
	return pr
}

// Rerun asks GitHub to run the failed jobs of run id again (actions: write).
func (g *github) Rerun(id int64) error {
	_, err := g.api("-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/actions/runs/%d/rerun-failed-jobs", id))
	return err
}

// BranchHead reads the commit branch's head is at.
func (g *github) BranchHead(branch string) (string, error) {
	out, err := g.api("repos/{owner}/{repo}/branches/"+url.PathEscape(branch), "--jq", ".commit.sha")
	if err != nil {
		if errors.Is(err, errNotFound) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// QuotaKilled reads the failed jobs of run r's attempt, and of each its
// annotations, then its log: one names the quota (NamesQuota), the run
// was refused for it. A log GitHub no longer keeps says nothing.
func (g *github) QuotaKilled(r Run) (bool, error) {
	out, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/actions/runs/%d/attempts/%d/jobs?per_page=100", r.ID, max(r.Attempt, 1)),
		"--jq", `.jobs[] | select(.conclusion == "failure") | .id`)
	if err != nil {
		return false, err
	}
	for _, job := range strings.Fields(string(out)) {
		notes, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/check-runs/%s/annotations?per_page=100", job), "--jq", ".[].message")
		if err != nil {
			return false, err
		}
		if NamesQuota(string(notes)) {
			return true, nil
		}
		log, err := g.api(fmt.Sprintf("repos/{owner}/{repo}/actions/jobs/%s/logs", job))
		switch {
		case errors.Is(err, errNotFound):
			continue
		case err != nil:
			return false, err
		case NamesQuota(string(log)):
			return true, nil
		}
	}
	return false, nil
}

// gitlabJob is what the re-run reads of a GitLab job.
type gitlabJob struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Retried  bool   `json:"retried"`
	Finished string `json:"finished_at"`
	Started  string `json:"started_at"`
	Created  string `json:"created_at"`
	Ref      string `json:"ref"`
	Commit   struct {
		ID string `json:"id"`
	} `json:"commit"`
	Pipeline struct {
		ID int64 `json:"id"`
	} `json:"pipeline"`
}

// gitlabPipeline is what the re-run reads of a GitLab pipeline.
type gitlabPipeline struct {
	ID      int64  `json:"id"`
	Ref     string `json:"ref"`
	SHA     string `json:"sha"`
	Created string `json:"created_at"`
	Updated string `json:"updated_at"`
}

// FailedRuns reads the failed pipelines updated since, and keeps each
// whose failed jobs are all LineJobs: the pipeline is the run, its id the
// run's, its name the line's job that failed, its end the last of theirs.
// A pipeline with another job failed, the project's own, is never touched.
// GitLab numbers no pipeline's attempts: a retry runs its jobs again in
// the same pipeline. Its Attempt is so its failed jobs' (attempts).
func (g *gitlab) FailedRuns(since time.Time) ([]Run, error) {
	out, err := g.api("--paginate", "projects/:id/pipelines?status=failed&per_page=100&updated_after="+url.QueryEscape(since.UTC().Format(time.RFC3339)))
	if err != nil {
		return nil, err
	}
	pipes, err := pages[gitlabPipeline](out)
	if err != nil {
		return nil, err
	}
	var all []Run
	for _, p := range pipes {
		tried, err := g.failedTries(p.ID)
		if err != nil {
			return nil, err
		}
		jobs := latest(tried)
		if len(jobs) == 0 || slices.ContainsFunc(jobs, func(j gitlabJob) bool { return !slices.Contains(LineJobs, j.Name) }) {
			continue
		}
		r := Run{ID: p.ID, Name: jobs[0].Name, Workflow: jobs[0].Name, Status: "completed", Started: p.Created,
			Updated: lastEnd(p.Updated, jobs), Branch: p.Ref, Head: p.SHA, Attempt: attempts(tried, jobs), PullRequest: mergeRequestOf(p.Ref)}
		if !r.Ended().Before(since) {
			all = append(all, r)
		}
	}
	return all, nil
}

// mergeRequestOf is the merge request a pipeline's ref names
// (refs/merge-requests/<iid>/head or /merge, a merge request pipeline's);
// 0 for a branch.
func mergeRequestOf(ref string) int {
	rest, ok := strings.CutPrefix(ref, "refs/merge-requests/")
	if !ok {
		return 0
	}
	iid, _, _ := strings.Cut(rest, "/")
	n, err := strconv.Atoi(iid)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// lastEnd is the last end of the jobs, or the pipeline's update when none says.
func lastEnd(updated string, jobs []gitlabJob) string {
	last := ""
	for _, j := range jobs {
		if j.Finished > last {
			last = j.Finished
		}
	}
	if t, err := time.Parse(time.RFC3339, last); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	if t, err := time.Parse(time.RFC3339, updated); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return updated
}

// failedTries lists a pipeline's failed jobs, the retried ones with them
// (Retried): each try of a job.
func (g *gitlab) failedTries(pipeline int64) ([]gitlabJob, error) {
	out, err := g.api("--paginate", fmt.Sprintf("projects/:id/pipelines/%d/jobs?scope[]=failed&include_retried=true&per_page=100", pipeline))
	if err != nil {
		return nil, err
	}
	return pages[gitlabJob](out)
}

// latest keeps of a pipeline's tries the latest of each job, the retried left out.
func latest(tried []gitlabJob) []gitlabJob {
	return slices.DeleteFunc(slices.Clone(tried), func(j gitlabJob) bool { return j.Retried })
}

// attempts is the pipeline's attempt, from 1: the most tries one of its
// failed jobs had, each failed retry of it one more.
func attempts(tried, jobs []gitlabJob) int {
	n := 1
	for _, j := range jobs {
		tries := 0
		for _, t := range tried {
			if t.Name == j.Name {
				tries++
			}
		}
		n = max(n, tries)
	}
	return n
}

// Rerun retries each failed job of pipeline id that is the line's.
func (g *gitlab) Rerun(id int64) error {
	tried, err := g.failedTries(id)
	if err != nil {
		return err
	}
	for _, j := range latest(tried) {
		if !slices.Contains(LineJobs, j.Name) {
			continue
		}
		if _, err := g.api("-X", "POST", fmt.Sprintf("projects/:id/jobs/%d/retry", j.ID)); err != nil {
			return err
		}
	}
	return nil
}

// QuotaKilled reads the log (trace) of each of pipeline r's failed jobs
// that is the line's, its latest try: one names the quota (NamesQuota),
// the pipeline was refused for it. GitLab keeps no annotation. A log it
// no longer keeps says nothing.
func (g *gitlab) QuotaKilled(r Run) (bool, error) {
	tried, err := g.failedTries(r.ID)
	if err != nil {
		return false, err
	}
	for _, j := range latest(tried) {
		if !slices.Contains(LineJobs, j.Name) {
			continue
		}
		log, err := g.api(fmt.Sprintf("projects/:id/jobs/%d/trace", j.ID))
		switch {
		case errors.Is(err, errNotFound):
			continue
		case err != nil:
			return false, err
		case NamesQuota(string(log)):
			return true, nil
		}
	}
	return false, nil
}

// BranchHead reads the commit branch's head is at.
func (g *gitlab) BranchHead(branch string) (string, error) {
	out, err := g.api("projects/:id/repository/branches/" + url.PathEscape(branch))
	if errors.Is(err, errNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var b struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(out, &b); err != nil {
		return "", err
	}
	return b.Commit.ID, nil
}

// quota reads GitLab's API budget from the RateLimit-* headers of one
// call (GET /version): GitLab has no call that says it alone.
func (g *gitlab) quota() (Budget, error) {
	if err := g.connect(); err != nil {
		return Budget{}, err
	}
	a, err := g.send(http.MethodGet, g.base+"/version", "", nil, true)
	if err != nil {
		return Budget{}, err
	}
	return headerBudget(a.header), nil
}

// headerBudget reads a budget from GitLab's RateLimit-Limit,
// RateLimit-Remaining and RateLimit-Reset (a Unix time); none, a budget
// with no limit.
func headerBudget(h http.Header) Budget {
	limit, err1 := strconv.Atoi(h.Get("RateLimit-Limit"))
	left, err2 := strconv.Atoi(h.Get("RateLimit-Remaining"))
	reset, err3 := strconv.ParseInt(h.Get("RateLimit-Reset"), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return Budget{}
	}
	return Budget{Resource: "api", Remaining: left, Limit: limit, Reset: time.Unix(reset, 0)}
}
