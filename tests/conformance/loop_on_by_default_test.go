package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The template's loop is on by default where it is not billed (#3260):
// a public repository, WORKLINE_LOOP_DISPATCH unset, dispatches; a
// private one, unset, starts no loop job; true turns it on anywhere,
// false keeps a dry run. workline's own copy is not read here: its line
// is off until 1.0.

// aliveStarts runs the template's alive step, no loop run going, the
// repository read as private ("true", "false"; "" for a read that
// fails), with env added; whether its loop job starts, and its log.
func aliveStarts(t *testing.T, private string, env ...string) (bool, string) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	wf := readLoop(t, loopTemplate)
	var alive loopStep
	for _, s := range wf.Jobs["alive"].Steps {
		if s.ID == "alive" {
			alive = s
		}
	}
	if alive.Run == "" {
		t.Fatalf("%s: no step alive in the job alive", loopTemplate)
	}
	if alive.Env["DISPATCH"] != "${{ vars.WORKLINE_LOOP_DISPATCH }}" {
		t.Errorf("%s: the alive step's DISPATCH is %q; want the variable WORKLINE_LOOP_DISPATCH, the one switch", loopTemplate, alive.Env["DISPATCH"])
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
[ "$1" = api ] || exit 1
case "$2" in
  repos/o/r) [ -n "$PRIVATE" ] || { echo 'HTTP 502' >&2; exit 1; }; echo "{\"private\":$PRIVATE}" | jq -r "$4" ;;
  *) echo '{"workflow_runs":[]}' | jq -r "$4" ;;
esac
`)
	out := filepath.Join(dir, "output")
	cmd := exec.Command("bash", "-e", "-c", alive.Run)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+out,
		"REPO=o/r", "GH_TOKEN=tok", "RUN=101", "AFTER=", "DISPATCH=", "PRIVATE="+private), env...)
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the alive step failed: %v\n%s", err, log)
	}
	b, _ := os.ReadFile(out)
	return strings.Contains(string(b), "start=true"), string(log)
}

// The loop starts by the variable and the repository's visibility
// Given the template's loop, no loop run going,
// When its workflow starts (a schedule, a label, a dispatch, a loop's
// successor),
// Then a public repository with nothing set starts its loop job; a
// private one with nothing set starts none, and says why and how to
// turn it on; true starts it anywhere; false starts it, a dry run; a
// visibility not read starts none, said, but a loop's successor, which
// goes on as before.
func TestLoopStartsWhereItIsOnByDefault(t *testing.T) {
	for _, c := range []struct {
		name, private string
		env           []string
		start         bool
		said          string
	}{
		{"public repository, nothing set", "false", nil, true, ""},
		{"private repository, nothing set", "true", nil, false, "WORKLINE_LOOP_DISPATCH"},
		{"private repository, nothing set, a loop's successor", "true", []string{"AFTER=50"}, false, "WORKLINE_LOOP_DISPATCH"},
		{"private repository, turned on", "true", []string{"DISPATCH=true"}, true, ""},
		{"private repository, turned off", "true", []string{"DISPATCH=false"}, true, ""},
		{"public repository, turned off", "false", []string{"DISPATCH=false"}, true, ""},
		{"visibility not read, nothing set", "", nil, false, "::warning"},
		{"visibility not read, nothing set, a loop's successor", "", []string{"AFTER=50"}, true, "::warning"},
	} {
		start, log := aliveStarts(t, c.private, c.env...)
		if start != c.start {
			t.Errorf("%s: the loop job starts %v; want %v:\n%s", c.name, start, c.start, log)
		}
		if c.said != "" && !strings.Contains(log, c.said) {
			t.Errorf("%s: the run does not say %q:\n%s", c.name, c.said, log)
		}
	}
}

// Not at every beat
// Given the template's loop on, no time set for the reconcile, and a
// reconcile that started 5 minutes ago and ended,
// When a beat runs,
// Then it starts no reconcile: the shipped gap has not passed.
func TestLoopStartsNoReconcileWithinItsShippedGap(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, loopTemplate), loopTemplate, "The beat")
	ready := make([]map[string]any, 0, 10)
	for i := 1; i <= 10; i++ {
		ready = append(ready, map[string]any{"id": i, "title": "Item", "body": "x", "labels": []string{"workline:ready"}})
	}
	st := loopState{"a reconcile ended within the gap", map[string]any{"issues": ready, "runs": []map[string]any{
		{"name": "workline develop reconcile", "workflow": "workline-develop.yml", "status": "completed", "success": true, "started": "2026-11-15T19:25:00Z", "updated": "2026-11-15T19:26:00Z"},
		{"name": "workline merge", "workflow": "workline-merge.yml", "status": "completed", "success": true, "started": "2026-11-15T19:00:00Z"},
		{"name": "workline gardening docs", "workflow": "workline-gardening.yml", "status": "completed", "success": true, "started": "2026-11-15T18:30:00Z"},
		{"name": "workline sample", "workflow": "workline-sample.yml", "status": "completed", "success": true, "started": "2026-11-09T05:45:00Z"},
	}}, 0}
	for _, dispatch := range dispatching(loopTemplate) {
		repo, bin, tmp, calls, _ := loopFixture(t, st)
		out := runBeat(t, beat.Run, repo, bin, tmp, "DISPATCH="+dispatch)
		if b, _ := os.ReadFile(calls); strings.Contains(string(b), "workline-develop.yml") {
			t.Errorf("DISPATCH=%q: a reconcile ended 5 min ago, the beat starts another: %s\n%s", dispatch, b, out)
		}
	}
}

// A start the forge says is not there is held for the loop's run
// Given the loop on, and tick listing the reconcile at every beat in a
// repository with no workline-develop.yml,
// When a beat's `gh workflow run` is answered that no such workflow
// exists, then the next beat runs,
// Then the first says it not dispatched, the next does not try again,
// held: a new repository's loop does not fail a start at every beat.
// Another failure (an HTTP 502) is still tried again at the next beat.
func TestLoopHoldsAStartOfAWorkflowNotThere(t *testing.T) {
	beat := loopStepNamed(t, readLoop(t, loopTemplate), loopTemplate, "The beat")
	dir := t.TempDir()
	bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls := filepath.Join(dir, "gh-calls")
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho '[{\"job\":\"reconcile\",\"why\":\"every tick\",\"key\":\"workline develop reconcile\"}]'\n")
	writeExec(t, filepath.Join(bin, "gh"), "#!/bin/bash\necho \"$*\" >> \""+calls+"\"\necho 'could not find any workflows named workline-develop.yml' >&2; exit 1\n")
	out := runBeat(t, beat.Run, dir, bin, tmp, "DISPATCH=")
	if !strings.Contains(out, "workline develop reconcile not dispatched") {
		t.Errorf("a start of a workflow not there is not said:\n%s", out)
	}
	if err := os.Remove(calls); err != nil {
		t.Fatal(err)
	}
	again := runBeatKeeping(t, beat.Run, dir, bin, tmp, "DISPATCH=")
	if b, _ := os.ReadFile(calls); len(b) > 0 {
		t.Errorf("the beat after tries the workflow not there again: %s\n%s", b, again)
	}
	if !strings.Contains(again, "held ") {
		t.Errorf("the beat after does not say the start held:\n%s", again)
	}
}

// A private repository with nothing set holds no runner
// Given the template on a private repository, WORKLINE_LOOP_DISPATCH
// unset,
// When the schedule, a label or a dispatch starts the loop's workflow
// (their events name the repository), or a pull request's check runs,
// Then the loop's alive job is skipped, and so is each check's restart
// job: nothing runs, nothing is billed. Public, or the variable set,
// they run.
func TestLoopOffOnAPrivateRepositoryHoldsNoRunner(t *testing.T) {
	alive := readLoop(t, loopTemplate).Jobs["alive"].If
	for _, c := range []struct {
		name  string
		ctx   map[string]string
		start bool
	}{
		{"private, nothing set, the schedule", map[string]string{"github.event_name": "schedule", "github.event.repository.private": "true"}, false},
		{"private, nothing set, a dispatch", map[string]string{"github.event_name": "workflow_dispatch", "github.event.repository.private": "true"}, false},
		{"private, nothing set, a label", map[string]string{"github.event_name": "issues", "github.event.label.name": "workline:ready", "github.event.repository.private": "true"}, false},
		{"private, true", map[string]string{"github.event_name": "schedule", "github.event.repository.private": "true", "vars.WORKLINE_LOOP_DISPATCH": "true"}, true},
		{"private, false", map[string]string{"github.event_name": "schedule", "github.event.repository.private": "true", "vars.WORKLINE_LOOP_DISPATCH": "false"}, true},
		{"public, nothing set", map[string]string{"github.event_name": "schedule", "github.event.repository.private": "false"}, true},
		{"an event that names no repository", map[string]string{"github.event_name": "schedule"}, true},
	} {
		if got := ghIf(t, alive, c.ctx); got != c.start {
			t.Errorf("the alive job, %s: runs %v; want %v (if: %s)", c.name, got, c.start, alive)
		}
	}
	for _, f := range []string{
		"../../defaults/ci/github/workline.yml",
		"../../defaults/ci/github/workline-bounds.yml",
		"../../defaults/ci/github/workline-warn.yml",
	} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				If string `yaml:"if"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		own := map[string]string{"github.event_name": "pull_request", "github.event.pull_request.head.repo.full_name": "o/r", "github.repository": "o/r"}
		for _, c := range []struct {
			name, private, dispatch string
			runs                    bool
		}{
			{"private, nothing set", "true", "", false},
			{"private, true", "true", "true", true},
			{"public, nothing set", "false", "", true},
		} {
			ctx := map[string]string{"github.event.repository.private": c.private, "vars.WORKLINE_LOOP_DISPATCH": c.dispatch}
			for k, v := range own {
				ctx[k] = v
			}
			if got := ghIf(t, wf.Jobs["loop"].If, ctx); got != c.runs {
				t.Errorf("%s, the restart job, %s: runs %v; want %v (if: %s)", f, c.name, got, c.runs, wf.Jobs["loop"].If)
			}
		}
	}
}
