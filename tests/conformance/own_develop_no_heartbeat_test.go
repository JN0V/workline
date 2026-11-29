package conformance

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// No heartbeat on workline's own line (#2420)
// Given workline's own develop workflow, which the template's change is
// ported to by hand,
// When its jobs, its input, its run name and its steps are read,
// Then no job is the heartbeat nor reconcile-due, the reconciler waits on
// no heartbeat and runs on `reconcile=true` alone, no step starts a run by
// `reconcile=next`, no run can be named `workline develop heartbeat`, and
// the environment workline-heartbeat is read nowhere: the loop's tick
// alone starts the reconcile.
func TestOwnDevelopWorkflowHasNoHeartbeat(t *testing.T) {
	const f = "../../.github/workflows/workline-develop.yml"
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		RunName string `yaml:"run-name"`
		On      struct {
			Dispatch struct {
				Inputs map[string]struct {
					Description string `yaml:"description"`
				} `yaml:"inputs"`
			} `yaml:"workflow_dispatch"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Needs any    `yaml:"needs"`
			If    string `yaml:"if"`
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	for _, gone := range []string{"heartbeat", "reconcile-due"} {
		if _, ok := wf.Jobs[gone]; ok {
			t.Errorf("%s: the job %q is still there", f, gone)
		}
	}
	rec, ok := wf.Jobs["reconcile"]
	if !ok {
		t.Fatalf("%s: no job reconcile: the loop's tick has none to start", f)
	}
	if strings.Contains(fmt.Sprint(rec.Needs), "heartbeat") || strings.Contains(rec.If, "heartbeat") ||
		strings.Contains(rec.If, "'next'") || !strings.Contains(rec.If, "inputs.reconcile == 'true'") {
		t.Errorf("%s: reconcile does not run on reconcile=true alone: needs %v, if %q", f, rec.Needs, rec.If)
	}
	if id := wf.Jobs["identity"]; strings.Contains(id.If, "'next'") {
		t.Errorf("%s: identity still runs for a heartbeat: %q", f, id.If)
	}
	if d := wf.On.Dispatch.Inputs["reconcile"].Description; strings.Contains(d, "next") || strings.Contains(d, "heartbeat") {
		t.Errorf("%s: the input reconcile still offers a heartbeat: %q", f, d)
	}
	if strings.Contains(wf.RunName, "heartbeat") || strings.Contains(wf.RunName, "'next'") ||
		!strings.Contains(wf.RunName, "inputs.reconcile == 'true' && 'workline develop reconcile'") {
		t.Errorf("%s: the run name still names a heartbeat run, or no longer the reconcile's: %q", f, wf.RunName)
	}
	for name, j := range wf.Jobs {
		for _, s := range j.Steps {
			if strings.Contains(s.Run, "reconcile=next") || strings.Contains(s.Run, "workline-heartbeat") || strings.Contains(s.Name, "heartbeat") {
				t.Errorf("%s: job %s, step %q still starts or reads a heartbeat", f, name, s.Name)
			}
		}
	}
}
