package backlog

import (
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// No issue zero: Given a local forge's issues, one whose state record keeps
// an act with no issue number (as an issue's own state does), and an act of
// the run that names no issue, When reconcile runs the backlog pass, Then
// it names no #0: no finding, in its place or its message, speaks of an
// issue that does not exist.
func TestReconcileNamesNoIssueZero(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the machine's hooks and settings stay out
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "") // in CI, the local forge refuses writes
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	l := &forge.Local{Repo: repo}
	id, err := l.Open("Export loses rows", "Rows are lost on export.", []string{record.LabelToRefine})
	if err != nil {
		t.Fatal(err)
	}
	st := record.State{Confirmed: "abc1234", Did: []record.Did{{Act: "sources", Level: record.Normal, Day: "2026-11-01"}}}
	if err := l.Comment(forge.Target{Kind: "issue", ID: id}, record.FormatState(st), record.StateMarker(role)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open("Export to JSON", "Please add a JSON export.", nil); err != nil {
		t.Fatal(err)
	}

	cfg := record.Config{
		Level:        record.Normal,
		Wait:         record.DefaultWait,
		MovedPercent: 100,
		Acts:         map[string]record.Setting{"unready": {Mode: record.Act}},
	}
	// An act that holds no issue number: the issue's own state leaves it out.
	noIssue := record.Proposal{Do: "unready", Why: "its spec changed"}
	plan, err := Decide(l, repo, role, cfg, map[int]record.Proposal{0: noIssue}, []int{id}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	zero := regexp.MustCompile(`#0\b`)
	for _, f := range plan.Findings {
		if zero.MatchString(f.Where) || zero.MatchString(f.Message) {
			t.Errorf("a finding names #0, an issue that does not exist: %+v", f)
		}
	}
	for _, d := range plan.Decisions {
		if d.Mode != record.Off && d.Act.Issue == 0 {
			t.Errorf("an act on no issue is planned: %+v", d)
		}
	}
}
