package conformance

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// No heartbeat
// Given the develop workflow, the template and the project's own,
// When its jobs, its run name and the steps of its reconciler are read,
// Then no job is the heartbeat nor the check that a reconcile is due, the
// reconciler does not wait on a heartbeat, no step starts a run by
// `reconcile=next`, and the run name has no `workline develop heartbeat`:
// no run of it can be named so. The reconciler's own run, `workline develop
// reconcile`, stays: the loop's tick starts it.
func TestDevelopWorkflowHasNoHeartbeat(t *testing.T) {
	for _, f := range []string{"../../defaults/ci/github/workline-develop.yml", "../../.github/workflows/workline-develop.yml"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			RunName string `yaml:"run-name"`
			Jobs    map[string]struct {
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
			t.Errorf("%s: no job reconcile: the loop's tick has none to start", f)
		}
		if strings.Contains(fmt.Sprint(rec.Needs), "heartbeat") {
			t.Errorf("%s: reconcile still needs the heartbeat: %v", f, rec.Needs)
		}
		if strings.Contains(rec.If, "heartbeat") || strings.Contains(rec.If, "'next'") {
			t.Errorf("%s: reconcile still runs on the heartbeat: %q", f, rec.If)
		}
		if strings.Contains(wf.RunName, "heartbeat") || strings.Contains(wf.RunName, "'next'") {
			t.Errorf("%s: the run name still names a heartbeat run: %q", f, wf.RunName)
		}
		if !strings.Contains(wf.RunName, "workline develop reconcile") {
			t.Errorf("%s: the reconciler's run is no longer named `workline develop reconcile`: %q", f, wf.RunName)
		}
		for name, j := range wf.Jobs {
			for _, s := range j.Steps {
				if strings.Contains(s.Run, "reconcile=next") || strings.Contains(s.Name, "heartbeat") {
					t.Errorf("%s: job %s, step %q still starts a heartbeat run", f, name, s.Name)
				}
			}
		}
	}
}
