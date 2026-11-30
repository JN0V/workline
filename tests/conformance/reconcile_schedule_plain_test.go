package conformance

import (
	enc "encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// scheduledReconcile is what one run of the develop template's reconcile
// step left behind: the step's error, what gh was asked to cancel, the
// calls to yq, and the arguments workline was called with.
type scheduledReconcile struct {
	err                      error
	out                      []byte
	cancelled, yq, workline  string
}

// runScheduledReconcile runs the template's reconcile step as GitHub runs
// it on its hourly schedule, 5 minutes after a reconcile succeeded, in a
// project whose config sets `routing.timed.reconcile.gap: 15`. Its gh,
// yq and workline are stand-ins: yq answers 15 and is noted when called;
// gh's cancel ends the job, here the step's shell.
func runScheduledReconcile(t *testing.T) scheduledReconcile {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	f := "../../defaults/ci/github/workline-develop.yml"
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatal(err)
	}
	var script string
	for _, s := range wf.Jobs["reconcile"].Steps {
		if strings.Contains(s.Run, "workline route reconcile") {
			script = s.Run
		}
	}
	if script == "" {
		t.Fatalf("%s: no step of the job reconcile runs `workline route reconcile`", f)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{filepath.Join(dir, ".workline"), bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".workline", "config.yaml"),
		[]byte("routing:\n  timed:\n    reconcile: {gap: 15}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runs := []map[string]any{{"display_title": "workline develop reconcile", "status": "completed", "conclusion": "success",
		"updated_at": time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)}}
	body, _ := enc.Marshal(map[string]any{"workflow_runs": runs})
	if err := os.WriteFile(filepath.Join(dir, "workflow_dispatch.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ = enc.Marshal(map[string]any{"workflow_runs": []map[string]any{}})
	if err := os.WriteFile(filepath.Join(dir, "schedule.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	cancelled, yqCalls, args := filepath.Join(dir, "cancelled"), filepath.Join(dir, "yq-called"), filepath.Join(dir, "args")
	writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
if [ "$1" = api ]; then
  ev=${2#*event=}; ev=${ev%%&*}
  exec jq -r "$4" "`+dir+`/$ev.json"
fi
if [ "$1 $2" = "run cancel" ]; then
  printf '%s\n' "$*" > "`+cancelled+`"
  kill -TERM "$PPID"
fi
exit 0
`)
	writeExec(t, filepath.Join(bin, "yq"), `#!/bin/bash
printf '%s\n' "$*" >> "`+yqCalls+`"
echo 15
`)
	writeExec(t, filepath.Join(bin, "workline"), `#!/bin/bash
printf '%s\n' "$*" >> "`+args+`"
echo '{}'
`)
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_STEP_SUMMARY="+filepath.Join(dir, "summary"), "GH_TOKEN=t",
		"GITHUB_EVENT_NAME=schedule", "GITHUB_REPOSITORY=o/r", "GITHUB_RUN_ID=42", "GITHUB_REF_NAME=main",
		"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main")
	out, err := cmd.CombinedOutput()
	r := scheduledReconcile{err: err, out: out}
	b, _ := os.ReadFile(cancelled)
	r.cancelled = string(b)
	b, _ = os.ReadFile(yqCalls)
	r.yq = string(b)
	b, _ = os.ReadFile(args)
	r.workline = string(b)
	return r
}

// The hourly run reconciles
// Given the develop workflow copied from the template,
// When its hourly schedule fires 5 minutes after a reconcile succeeded,
// Then it reconciles, and the step ends well, its run cancelled by no one.
func TestScheduledReconcileReconcilesWithinTheGap(t *testing.T) {
	r := runScheduledReconcile(t)
	if r.err != nil {
		t.Errorf("the hourly step did not end well (it must end success, not cancelled): %v\n%s", r.err, r.out)
	}
	if r.cancelled != "" {
		t.Errorf("the hourly run cancelled a run: %q", r.cancelled)
	}
	if !strings.Contains(r.workline, "route reconcile") {
		t.Errorf("the hourly run did not reconcile: workline called with %q\n%s", r.workline, r.out)
	}
}

// No gap read in the workflow
// Given a config with `routing.timed.reconcile.gap: 15`,
// When the hourly run starts,
// Then it reads no gap and cancels no run.
func TestScheduledReconcileReadsNoGap(t *testing.T) {
	r := runScheduledReconcile(t)
	if r.yq != "" {
		t.Errorf("the hourly run read the config with yq: %q", r.yq)
	}
	if r.cancelled != "" {
		t.Errorf("the hourly run cancelled a run: %q", r.cancelled)
	}
}
