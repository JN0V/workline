package gitlab

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// An unknown task: Given a schedule setting a WORKLINE_TASK no job of the
// template runs, as an older template's release-docs, When its pipeline
// starts, Then the gardening fails at once, naming the variable; a
// schedule with no WORKLINE_TASK gardens.
func TestGardenFailsOnAScheduleWithAnUnknownTask(t *testing.T) {
	data, err := os.ReadFile("workline.gitlab-ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]any
	if err := yaml.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	garden, _ := top[".workline:garden"].(map[string]any)
	steps, _ := garden["before_script"].([]any)
	if len(steps) == 0 || !strings.Contains(fmt.Sprint(steps[0]), "WORKLINE_TASK") {
		t.Fatalf("the gardening's first step does not read WORKLINE_TASK: %v", steps)
	}
	run := func(task string) (string, error) {
		cmd := exec.Command("sh", "-c", fmt.Sprint(steps[0]))
		cmd.Env = append(os.Environ(), "WORKLINE_TASK="+task)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run("release-docs"); err == nil || !strings.Contains(out, "WORKLINE_TASK=release-docs") {
		t.Errorf("a schedule with WORKLINE_TASK=release-docs does not fail naming it: %v: %s", err, out)
	}
	if out, err := run(""); err != nil {
		t.Errorf("a schedule with no WORKLINE_TASK fails: %v: %s", err, out)
	}
}
