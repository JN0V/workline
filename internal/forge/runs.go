package forge

// The CI runs of the line's jobs, by the name each was started under:
// what `workline tick` reads to know a job going, and when one last ran
// (ADR-0069 §5). Read only.

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Run is one CI run: Name, the name it was started under (a GitHub
// run-name, its display title); Workflow, the file it runs; Status,
// requested, queued, waiting, pending, in_progress or completed; Success, it ended
// green; Started and Updated, RFC 3339.
type Run struct {
	Name     string `json:"name"`
	Workflow string `json:"workflow,omitempty"`
	Status   string `json:"status"`
	Success  bool   `json:"success,omitempty"`
	Started  string `json:"started"`
	Updated  string `json:"updated,omitempty"`
	// ID is the forge's id of it (GitLab's: its pipeline's); Branch and
	// Head, the branch it ran for and the commit; Attempt, which run of
	// it this is, from 1 (GitHub's run_attempt; GitLab's, its failed
	// jobs' tries, FailedRuns); 0 when unread. What the reconciler's
	// re-run reads (Reruns).
	ID      int64  `json:"id,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Head    string `json:"head,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
	// PullRequest is the pull or merge request the run is for, as the
	// forge says it: GitHub's first of pull_requests, or, for an apply
	// run another run's end started (workflow_run, on the default
	// branch), that run's (FailedRuns); GitLab's, its merge request
	// pipeline's; 0 when none. Event and Created, GitHub's event and the
	// run's creation, its first attempt's, what that search reads.
	PullRequest int    `json:"pull-request,omitempty"`
	Event       string `json:"event,omitempty"`
	Created     string `json:"created,omitempty"`
}

// Going says whether the run is queued, waiting or running.
func (r Run) Going() bool { return r.Status != "completed" }

// RunsPages bounds a workflow's listing: past it, older runs are not
// read, and a job whose last run is older is said due.
const RunsPages = 5

// Runs is a forge that lists its CI runs.
type Runs interface {
	// RunsGoing lists every run queued, waiting or running, of any
	// workflow.
	RunsGoing() ([]Run, error)
	// RunsSince lists workflow's runs started at since or after, newest
	// first, RunsPages pages at most.
	RunsSince(workflow string, since time.Time) ([]Run, error)
}

// ErrNoRuns: the forge lists no CI runs (a forge kept in this clone, a
// command's): no timed job is said due on a guess.
var ErrNoRuns = errors.New("this forge lists no CI runs")

// RunsOf is f's runs, or ErrNoRuns.
func RunsOf(f Forge) (Runs, error) {
	if r, ok := f.(Runs); ok && f != nil {
		return r, nil
	}
	return nil, ErrNoRuns
}

// RunsWindow is how far back a role's `runs` input reads, from the run's
// own time: the same for every role, never declared. The inputs a role
// may declare: §2 "Inputs, from a short fixed list" of the decision
// record docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md.
const RunsWindow = 7 * 24 * time.Hour

// Recent is a forge that lists its CI runs of every workflow over a
// window: a role's `runs` input.
type Recent interface {
	// RunsAfter lists the runs of every workflow started at since or
	// after, newest first, RunsPages pages at most.
	RunsAfter(since time.Time) ([]Run, error)
}

// RunsBack is f's runs of every workflow started in the RunsWindow before
// now, newest first; ErrNoRuns from a forge that lists none, and the
// forge's own error where its reader is a gap (GitLab's).
func RunsBack(f Forge, now time.Time) ([]Run, error) {
	r, ok := f.(Recent)
	if !ok || f == nil {
		return nil, ErrNoRuns
	}
	return r.RunsAfter(now.Add(-RunsWindow))
}

var _ = []Recent{&github{}, &gitlab{}, &Fake{}}

// started says whether the run started at since or after.
func started(r Run, since time.Time) bool {
	t, err := time.Parse(time.RFC3339, r.Started)
	return err == nil && !t.Before(since)
}

// RunsAfter: the file's runs of every workflow started at since or
// after, newest first.
func (f *Fake) RunsAfter(since time.Time) ([]Run, error) {
	all, err := f.runs()
	all = slices.DeleteFunc(all, func(r Run) bool { return !started(r, since) })
	slices.SortStableFunc(all, func(a, b Run) int { return -compareTimes(a.Started, b.Started) })
	return all, err
}

func (f *Fake) runs() ([]Run, error) {
	s, err := f.load()
	if err != nil {
		return nil, err
	}
	if s.RunsUnread != "" {
		return nil, fmt.Errorf("%w: %s", ErrUnreachable, s.RunsUnread)
	}
	return s.Runs, nil
}

// RunsGoing: the file's runs not completed.
func (f *Fake) RunsGoing() ([]Run, error) {
	all, err := f.runs()
	return slices.DeleteFunc(all, func(r Run) bool { return !r.Going() }), err
}

// RunsSince: the file's runs of workflow started at since or after,
// newest first.
func (f *Fake) RunsSince(workflow string, since time.Time) ([]Run, error) {
	all, err := f.runs()
	all = slices.DeleteFunc(all, func(r Run) bool {
		t, err := time.Parse(time.RFC3339, r.Started)
		return r.Workflow != workflow || err != nil || t.Before(since)
	})
	slices.SortStableFunc(all, func(a, b Run) int { return -compareTimes(a.Started, b.Started) })
	return all, err
}

func compareTimes(a, b string) int {
	ta, _ := time.Parse(time.RFC3339, a)
	tb, _ := time.Parse(time.RFC3339, b)
	return ta.Compare(tb)
}

// githubRunJQ keeps of a run what Run holds.
const githubRunJQ = `{name: .display_title, workflow: (.path | split("/") | last | split("@") | first), status, success: (.conclusion == "success"), started: (.run_started_at // .created_at), updated: .updated_at, id, branch: .head_branch, head: .head_sha, attempt: .run_attempt, "pull-request": (.pull_requests[0].number // 0), event, created: .created_at}`

// goingLookBack: how far back the runs going are looked for. GitHub
// cancels a run queued a day; one going longer, waiting on a person's
// approval, is not read.
const goingLookBack = 24 * time.Hour

// RunsGoing reads the runs created in the last day, of every workflow,
// and keeps those not completed: requested, queued, waiting, pending or
// in progress (#1761). One call when fewer than 100 (#1762), RunsPages
// at most; read conditionally, the listing costs no quota when no run
// changed.
func (g *github) RunsGoing() ([]Run, error) {
	all, err := g.runs("repos/{owner}/{repo}/actions/runs", time.Now().Add(-goingLookBack), `select(.status != "completed") | `)
	return slices.DeleteFunc(all, func(r Run) bool { return !r.Going() }), err
}

// RunsSince reads workflow's runs created since, page by page, until no
// page follows or RunsPages are read.
func (g *github) RunsSince(workflow string, since time.Time) ([]Run, error) {
	all, err := g.runs(fmt.Sprintf("repos/{owner}/{repo}/actions/workflows/%s/runs", url.PathEscape(workflow)), since, "")
	return slices.DeleteFunc(all, func(r Run) bool {
		t, err := time.Parse(time.RFC3339, r.Started)
		return err == nil && t.Before(since)
	}), err
}

// RunsAfter reads the runs of every workflow created since, page by
// page, until no page follows or RunsPages are read.
func (g *github) RunsAfter(since time.Time) ([]Run, error) {
	all, err := g.runs("repos/{owner}/{repo}/actions/runs", since, "")
	return slices.DeleteFunc(all, func(r Run) bool { return !started(r, since) }), err
}

// runs reads a listing of runs created since, filter applied. since is
// asked to the hour before: the same address from one tick to the next
// within the hour, whose answer is then kept (#1762); the caller keeps
// those it needs.
func (g *github) runs(endpoint string, since time.Time, filter string) ([]Run, error) {
	var all []Run
	created := url.QueryEscape(">=" + since.UTC().Truncate(time.Hour).Format(time.RFC3339))
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	for page := 1; page <= RunsPages; page++ {
		out, next, err := g.listing(fmt.Sprintf("%s%sper_page=100&page=%d&created=%s", endpoint, sep, page, created), ".workflow_runs[] | "+filter+githubRunJQ)
		if err != nil {
			return nil, err
		}
		runs, err := lines[Run](out)
		if err != nil {
			return nil, err
		}
		all = append(all, runs...)
		if !next {
			break
		}
	}
	return all, nil
}
