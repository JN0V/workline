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

// The template's hourly schedule keeps the line's reconcile gap (#2420):
// where the loop's tick also runs, a reconcile of the tick's may have
// ended minutes before the schedule fires; within
// `routing.timed.reconcile.gap` of that end, the schedule's run
// reconciles nothing. A reconcile the tick or a person dispatched is
// not held: the tick already kept the gap. A run that reconciled nothing
// cancels itself: ended a success, the lookup would read it as the last
// reconcile, and a gap above the schedule's hour would skip every hour.
func TestScheduledReconcileKeepsTheGap(t *testing.T) {
	for _, tool := range []string{"jq", "yq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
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
	const gap15 = "routing:\n  timed:\n    reconcile: {gap: 15}\n"
	cases := []struct {
		name, event, config string
		ended               time.Duration // the last reconcile ended this long ago
		reconciles          bool
		skipped             time.Duration // a schedule run that skipped, cancelled, ended this long ago; 0: none
	}{
		{"the schedule, 5 min after the tick's reconcile", "schedule", gap15, 5 * time.Minute, false, 0},
		{"the schedule, 20 min after", "schedule", gap15, 20 * time.Minute, true, 0},
		{"the tick's dispatch, 5 min after", "workflow_dispatch", gap15, 5 * time.Minute, true, 0},
		{"the schedule, no gap set", "schedule", "routing:\n  timed:\n    nightly: {at: \"17 2 * * *\"}\n", 5 * time.Minute, true, 0},
		{"the schedule, the reconcile off", "schedule", "routing:\n  timed:\n    reconcile: off\n", 5 * time.Minute, true, 0},
		{"the schedule, no config", "schedule", "", 5 * time.Minute, true, 0},
		// A gap above the schedule's hour: the run an hour ago skipped
		// and cancelled itself; read as a reconcile, it would hold this
		// one too, and every hour after.
		{"the schedule, gap 90, 100 min after, a skipped run 40 min ago", "schedule",
			"routing:\n  timed:\n    reconcile: {gap: 90}\n", 100 * time.Minute, true, 40 * time.Minute},
	}
	for _, c := range cases {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(filepath.Join(dir, ".workline"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if c.config != "" {
			if err := os.WriteFile(filepath.Join(dir, ".workline", "config.yaml"), []byte(c.config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runs := []map[string]any{{"display_title": "workline develop reconcile", "status": "completed", "conclusion": "success",
			"updated_at": time.Now().UTC().Add(-c.ended).Format(time.RFC3339)}}
		body, _ := enc.Marshal(map[string]any{"workflow_runs": runs})
		if err := os.WriteFile(filepath.Join(dir, "workflow_dispatch.json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		sched := []map[string]any{}
		if c.skipped > 0 {
			sched = append(sched, map[string]any{"display_title": "workline develop reconcile", "status": "completed", "conclusion": "cancelled",
				"updated_at": time.Now().UTC().Add(-c.skipped).Format(time.RFC3339)})
		}
		body, _ = enc.Marshal(map[string]any{"workflow_runs": sched})
		if err := os.WriteFile(filepath.Join(dir, "schedule.json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		args := filepath.Join(dir, "args")
		cancelled := filepath.Join(dir, "cancelled")
		// GitHub's cancel ends the job: here, the step's shell.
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
		writeExec(t, filepath.Join(bin, "workline"), `#!/bin/bash
printf '%s\n' "$*" >> "`+args+`"
echo '{}'
`)
		summary := filepath.Join(dir, "summary")
		cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_STEP_SUMMARY="+summary, "GH_TOKEN=t",
			"GITHUB_EVENT_NAME="+c.event, "GITHUB_REPOSITORY=o/r", "GITHUB_RUN_ID=42", "GITHUB_REF_NAME=main",
			"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main")
		out, err := cmd.CombinedOutput()
		cancel, _ := os.ReadFile(cancelled)
		if !c.reconciles {
			// Its run must not end a success, read as a reconcile.
			if err == nil || !strings.Contains(string(cancel), "run cancel 42") {
				t.Errorf("%s, %s: the run that reconciled nothing did not cancel itself (step error %v, gh %q)\n%s", f, c.name, err, cancel, out)
			}
		} else if err != nil || len(cancel) > 0 {
			t.Errorf("%s, %s: the step failed or cancelled itself (%q): %v\n%s", f, c.name, cancel, err, out)
			continue
		}
		got, _ := os.ReadFile(args)
		if ran := strings.Contains(string(got), "route reconcile"); ran != c.reconciles {
			t.Errorf("%s, %s: reconciled %v, want %v (workline called with %q)", f, c.name, ran, c.reconciles, got)
		}
		said, _ := os.ReadFile(summary)
		if !c.reconciles && !strings.Contains(string(said), "within the gap of 15 min") {
			t.Errorf("%s, %s: the summary says %q, want why no reconcile", f, c.name, said)
		}
	}
}
