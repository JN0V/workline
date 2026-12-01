package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// workline's own required checks, which the template's loop restart
// (#2451) is ported to by hand (#2445).
var ownRestartingChecks = []string{
	"../../.github/workflows/workline.yml",
	"../../.github/workflows/workline-bounds.yml",
	"../../.github/workflows/workline-warn.yml",
}

// ownLoopJob reads the job `loop` of workline's own workflow f.
func ownLoopJob(t *testing.T, f string) (job struct {
	If          string            `yaml:"if"`
	Permissions map[string]string `yaml:"permissions"`
	Steps       []loopStep        `yaml:"steps"`
}) {
	t.Helper()
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	n, ok := wf.Jobs["loop"]
	if !ok {
		t.Fatalf("%s: no job loop restarting a dead loop", f)
	}
	if err := n.Decode(&job); err != nil {
		t.Fatalf("%s, job loop: %v", f, err)
	}
	if len(job.Steps) != 1 {
		t.Fatalf("%s, job loop: %d steps; want the one restarting the loop", f, len(job.Steps))
	}
	return job
}

// runOwnRestart runs the loop job's step of f with a gh answering the
// loop's runs from runs (status → ids) and failing as fail says; it
// returns the step's output and the `gh workflow run` calls it sent.
func runOwnRestart(t *testing.T, f string, runs map[string]string, fail string) (string, []string) {
	t.Helper()
	job := ownLoopJob(t, f)
	dir := t.TempDir()
	bin, calls := filepath.Join(dir, "bin"), filepath.Join(dir, "gh-calls")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	var cases strings.Builder
	for s, ids := range runs {
		fmt.Fprintf(&cases, "  *status=%s\\&*) echo %q ;;\n", s, ids)
	}
	writeExec(t, filepath.Join(bin, "gh"), fmt.Sprintf(`#!/bin/bash
if [ "$1 $2" = "workflow run" ]; then
  [ %[2]q = dispatch ] && { echo 'HTTP 403' >&2; exit 1; }
  echo "$*" >> %[1]q; exit 0
fi
[ %[2]q = read ] && { echo 'HTTP 404' >&2; exit 1; }
case "$2" in
%[3]s  *) echo "" ;;
esac
`, calls, fail, cases.String()))
	cmd := exec.Command("bash", "-e", "-c", job.Steps[0].Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "REPO=o/r", "BRANCH=main", "GH_TOKEN=tok")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: the restart failed its job: %v\n%s", f, err, out)
	}
	b, _ := os.ReadFile(calls)
	var sent []string
	for _, line := range strings.Split(string(b), "\n") {
		if line != "" {
			sent = append(sent, line)
		}
	}
	return string(out), sent
}

// Restarted by a check, on workline's own repository
// Given no loop run alive on workline's repository,
// When one of its required checks runs on a pull request from one of its
// branches,
// Then a loop run starts within that check's run, on main; and given a
// loop run alive, 10 checks in the same minute start none.
func TestOwnChecksRestartADeadLoop(t *testing.T) {
	for _, f := range ownRestartingChecks {
		if got := restartCalls(t, f, false); len(got) != 1 || !strings.HasPrefix(got[0], "workflow run workline-loop.yml") ||
			!strings.Contains(got[0], "--ref main") {
			t.Errorf("%s: with no loop run alive the check sent %q; want one `workflow run workline-loop.yml --ref main`", f, got)
		}
		for i := 1; i <= 10; i++ {
			if got := restartCalls(t, f, true); len(got) != 0 {
				t.Errorf("%s: check %d, a loop run alive, started the loop: %q", f, i, got)
			}
		}
	}
}

// No run for nothing, on workline's own repository
// Given a loop run queued, in progress, pending or waiting in the
// concurrency group (the states the loop's alive job reads),
// When a check runs,
// Then it starts no loop run; and the runs unread or the dispatch
// refused, the check says so and its job stays green, with actions:
// write alone, skipped on a fork's pull request (pull_request_target's
// too: bounds compares the head's repository, not the event's name).
func TestOwnChecksRestartReadsTheLoopsStates(t *testing.T) {
	for _, f := range ownRestartingChecks {
		job := ownLoopJob(t, f)
		if !reflect.DeepEqual(job.Permissions, map[string]string{"actions": "write"}) {
			t.Errorf("%s, job loop: permissions %v; want actions: write alone", f, job.Permissions)
		}
		if !strings.Contains(job.If, "github.event.pull_request.head.repo.full_name == github.repository") {
			t.Errorf("%s, job loop: not skipped on a fork's pull request: if %q", f, job.If)
		}
		if strings.HasSuffix(f, "workline-bounds.yml") && strings.Contains(job.If, "event_name") {
			t.Errorf("%s, job loop: on pull_request_target a condition on the event's name lets a fork through: if %q", f, job.If)
		}
		for _, s := range []string{"queued", "in_progress", "pending", "waiting"} {
			if _, got := runOwnRestart(t, f, map[string]string{s: "60"}, ""); len(got) != 0 {
				t.Errorf("%s: a loop run %s, the check started another: %q", f, s, got)
			}
		}
		if _, got := runOwnRestart(t, f, nil, ""); len(got) != 1 || !strings.Contains(got[0], "--ref main") {
			t.Errorf("%s: no loop run in any state, the check sent %q; want one dispatch on main", f, got)
		}
		for _, c := range []struct{ fail, want string }{{"read", "not read"}, {"dispatch", "could not be started"}} {
			if out, got := runOwnRestart(t, f, nil, c.fail); len(got) != 0 || !strings.Contains(out, c.want) {
				t.Errorf("%s, %s refused: sent %q, said:\n%s", f, c.fail, got, out)
			}
		}
	}
}

// Restarts together leave exactly one, on workline's own loop
// Given several loop runs started together with no loop alive, or a
// successor waiting in the group,
// When each run's alive job looks for a loop,
// Then only the oldest starts; a run newer than a live, queued, pending
// or waiting one ends; a loop's successor always starts.
func TestOwnLoopRestartsTogetherLeaveExactlyOne(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	f := "../../.github/workflows/workline-loop.yml"
	var alive loopStep
	for _, s := range readLoop(t, f).Jobs["alive"].Steps {
		if s.ID == "alive" {
			alive = s
		}
	}
	if alive.Run == "" {
		t.Fatalf("%s: no step alive in the job alive", f)
	}
	gh := `#!/bin/bash
[ "$1" = api ] || exit 1
status=${2##*status=}; status=${status%%&*}
jq -r --arg s "$status" '{workflow_runs: [.[] | select(.status == $s)]}' "$RUNS" | jq -r "$4"
`
	starts := func(runs string, run int, after string) bool {
		t.Helper()
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeExec(t, filepath.Join(bin, "gh"), gh)
		if err := os.WriteFile(filepath.Join(dir, "runs.json"), []byte(runs), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "output")
		cmd := exec.Command("bash", "-e", "-c", alive.Run)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+out, "RUNS="+filepath.Join(dir, "runs.json"),
			"REPO=o/r", "GH_TOKEN=tok", fmt.Sprintf("RUN=%d", run), "AFTER="+after)
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the alive step failed: %v\n%s", err, o)
		}
		b, _ := os.ReadFile(out)
		return strings.Contains(string(b), "start=true")
	}
	for _, c := range []struct {
		name, runs string
		want       map[int]bool
	}{
		{"three restarts together", `[{"id":101,"status":"in_progress"},{"id":102,"status":"in_progress"},{"id":103,"status":"queued"}]`,
			map[int]bool{101: true, 102: false, 103: false}},
		{"a successor waiting", `[{"id":60,"status":"waiting"},{"id":101,"status":"in_progress"}]`, map[int]bool{101: false}},
		{"a successor pending", `[{"id":60,"status":"pending"},{"id":101,"status":"in_progress"}]`, map[int]bool{101: false}},
	} {
		for run, want := range c.want {
			if got := starts(c.runs, run, ""); got != want {
				t.Errorf("%s, run %d: start %v; want %v", c.name, run, got, want)
			}
		}
	}
	if !starts(`[{"id":50,"status":"in_progress"},{"id":101,"status":"in_progress"}]`, 101, "50") {
		t.Errorf("a loop's successor did not start")
	}
}
