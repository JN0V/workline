package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// labelRunSeen: the template's run, with the id run, started by putting
// label on an issue or a pull request (event), while runs (the loop's
// runs, as GitHub's API lists them, each with its event and its jobs)
// exist; whether that run's loop starts. The gh stub answers the runs
// of the status asked, a run's jobs, and a single run, each through the
// --jq the step gives.
func labelRunSeen(t *testing.T, event, label, runs string, run int) bool {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	f := loopFiles[0]
	wf := readLoop(t, f)
	alive := wf.Jobs["alive"]
	if !ghIf(t, alive.If, map[string]string{"github.event_name": event, "github.event.label.name": label}) {
		return false
	}
	var step loopStep
	for _, s := range alive.Steps {
		if s.ID == "alive" {
			step = s
		}
	}
	if step.Run == "" {
		t.Fatalf("%s: no step alive in the job alive", f)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
[ "$1" = api ] || exit 1
ep=$2; expr=""
shift 2
while [ $# -gt 0 ]; do
  case "$1" in --jq|-q) expr=$2; shift ;; esac
  shift
done
case "$ep" in
  repos/o/r) body='{"private":false}' ;;
  */runs/*/jobs*)
    id=${ep#*/runs/}; id=${id%%/*}
    body=$(jq -c --argjson id "$id" '{jobs: ([.[] | select(.id == $id) | .jobs // []] | add // [])}' "$RUNS") ;;
  */runs/[0-9]*)
    id=${ep#*/runs/}; id=${id%%[/?]*}
    body=$(jq -c --argjson id "$id" '[.[] | select(.id == $id)][0]' "$RUNS") ;;
  *)
    status=${ep##*status=}; status=${status%%&*}
    body=$(jq -c --arg s "$status" '{workflow_runs: [.[] | select(.status == $s)]}' "$RUNS") ;;
esac
if [ -n "$expr" ]; then printf '%s' "$body" | jq -r "$expr"; else printf '%s\n' "$body"; fi
`)
	if err := os.WriteFile(filepath.Join(dir, "runs.json"), []byte(runs), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "output")
	cmd := exec.Command("bash", "-e", "-c", step.Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+out, "RUNS="+filepath.Join(dir, "runs.json"),
		"REPO=o/r", "GH_TOKEN=tok", fmt.Sprintf("RUN=%d", run), "AFTER=", "GITHUB_EVENT_NAME="+event)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the alive step failed: %v\n%s", err, o)
	}
	b, _ := os.ReadFile(out)
	return strings.Contains(string(b), "start=true")
}

// seenRun: a run as the API lists it, with its event and its jobs.
func seenRun(id int, status, event, jobs string) string {
	return fmt.Sprintf(`{"id":%d,"status":%q,"event":%q,"jobs":[%s]}`, id, status, event, jobs)
}

const (
	jobsSkipped   = `{"name":"alive","status":"completed","conclusion":"skipped"},{"name":"loop","status":"completed","conclusion":"skipped"}`
	jobsLooping   = `{"name":"alive","status":"completed","conclusion":"success"},{"name":"loop","status":"in_progress","conclusion":null}`
	jobsAliveOpen = `{"name":"alive","status":"in_progress","conclusion":null}`
)

// Other label just before
// Given no loop alive,
// When `bug` then `workline:ready` are put within seconds,
// Then a loop run starts within minutes: the run of `bug` is still queued
// but its alive job skipped it, so it is no loop, and the `workline:ready`
// run's alive job lets its loop start.
func TestLoopLabelAfterAnotherLabelStartsALoop(t *testing.T) {
	for _, event := range labelEvents {
		runs := "[" + strings.Join([]string{
			seenRun(100, "queued", event, jobsSkipped),
			seenRun(101, "queued", event, jobsAliveOpen),
		}, ",") + "]"
		if !labelRunSeen(t, event, "workline:ready", runs, 101) {
			t.Errorf("%s labeled %q after another label, no loop alive: the older run of the other label, queued, stops the loop from starting", event, "workline:ready")
		}
	}
}

// Still one at a time
// Given a loop alive,
// When a `workline:` label is put,
// Then no second loop runs: the alive loop's run (started by a schedule,
// or itself by a `workline:` label) or an older `workline:` label's run
// still queued ends the new run at its alive job, with or without a run
// of another label, skipped, between.
func TestLoopLabelWithALoopAliveStartsNoSecondLoop(t *testing.T) {
	for _, event := range labelEvents {
		cases := map[string][]string{
			"a loop of the schedule, an other label's run between": {
				seenRun(50, "in_progress", "schedule", jobsLooping),
				seenRun(100, "queued", event, jobsSkipped),
			},
			"a loop started by a workline: label": {
				seenRun(50, "in_progress", event, jobsLooping),
			},
			"a loop started by a workline: label, an other label's run between": {
				seenRun(50, "in_progress", event, jobsLooping),
				seenRun(100, "queued", event, jobsSkipped),
			},
			"an older workline: label's run still queued": {
				seenRun(60, "queued", event, jobsAliveOpen),
			},
			"an older workline: label's run queued, an other label's run between": {
				seenRun(60, "queued", event, jobsAliveOpen),
				seenRun(100, "queued", event, jobsSkipped),
			},
		}
		for name, older := range cases {
			runs := "[" + strings.Join(append(older, seenRun(101, "queued", event, jobsAliveOpen)), ",") + "]"
			if labelRunSeen(t, event, "workline:ready", runs, 101) {
				t.Errorf("%s labeled %q, %s: the run starts a second loop", event, "workline:ready", name)
			}
		}
	}
}
