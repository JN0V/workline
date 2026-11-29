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

// The reconciler's step, run as GitHub runs it, `gh` and `workline`
// stand-ins (#2420): it tells the line when the last reconcile ended, the
// newest of its runs that succeeded, `workline develop reconcile`, whether
// the loop's tick dispatched it or, where no loop runs, the template's
// hourly schedule started it. A heartbeat's run, from before the change,
// is no reconcile of the tick's. The step is read from the workflow
// shipped in defaults/ci/github, the one that keeps the schedule.
func TestReconcileReadsTheLastFromTheTickAndTheSchedule(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	at := func(d time.Duration) string {
		return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC).Add(-d).Format(time.RFC3339)
	}
	run := func(title, conclusion string, ended time.Duration) map[string]any {
		return map[string]any{"display_title": title, "status": "completed", "conclusion": conclusion, "updated_at": at(ended)}
	}
	const rec, beat, issue = "workline develop reconcile", "workline develop heartbeat", "workline develop #5"
	cases := []struct {
		name               string
		dispatch, schedule []map[string]any
		last               string // "" none said
	}{
		{"the tick's, newer than the schedule's", []map[string]any{run(rec, "success", 10 * time.Minute)},
			[]map[string]any{run(rec, "success", 40 * time.Minute)}, at(10 * time.Minute)},
		{"the schedule's, newer than the tick's", []map[string]any{run(issue, "success", time.Minute), run(rec, "success", 50 * time.Minute)},
			[]map[string]any{run(rec, "success", 20 * time.Minute)}, at(20 * time.Minute)},
		{"a heartbeat's and a failed one are not the last", []map[string]any{run(beat, "success", time.Minute), run(rec, "failure", 2 * time.Minute), run(rec, "success", 30 * time.Minute)},
			nil, at(30 * time.Minute)},
		{"none ever", []map[string]any{run(issue, "success", time.Minute)}, nil, ""},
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
	for _, c := range cases {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		for event, runs := range map[string][]map[string]any{"workflow_dispatch": c.dispatch, "schedule": c.schedule} {
			body, _ := enc.Marshal(map[string]any{"workflow_runs": append([]map[string]any{}, runs...)})
			if err := os.WriteFile(filepath.Join(dir, event+".json"), body, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		args := filepath.Join(dir, "args")
		// gh api URL --jq F: the URL's event's runs through jq; gh run list: none.
		writeExec(t, filepath.Join(bin, "gh"), `#!/bin/bash
if [ "$1" = api ]; then
  ev=${2#*event=}; ev=${ev%%&*}
  exec jq -r "$4" "`+dir+`/$ev.json"   # gh --jq prints a string raw
fi
exit 0
`)
		writeExec(t, filepath.Join(bin, "workline"), `#!/bin/bash
printf '%s\n' "$*" >> "`+args+`"
echo '{}'
`)
		cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_STEP_SUMMARY="+filepath.Join(dir, "summary"), "GH_TOKEN=t",
			"GITHUB_REPOSITORY=o/r", "GITHUB_REF_NAME=main", "GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s, %s: the step failed: %v\n%s", f, c.name, err, out)
			continue
		}
		got, _ := os.ReadFile(args)
		said := strings.Contains(string(got), "--input last=")
		if c.last == "" && said || c.last != "" && !strings.Contains(string(got), "--input last="+c.last+" ") {
			t.Errorf("%s, %s: workline route reconcile called with %q, want the last %q", f, c.name, got, c.last)
		}
	}
}
