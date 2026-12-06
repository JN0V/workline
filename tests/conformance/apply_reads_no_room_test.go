package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Given the developer applying one step on a repository with 62 open
// issues, When its apply job ends (every shell step of the job run as
// GitHub runs it, `workline` and `gh` stand-ins logging what they are
// asked; the step that downloads the engine is not run, the stand-in
// takes its place), Then it sent no `route reconcile` call, and started
// no run: the loop's beat starts the next step (#2444). The job
// checked is the one the project ships as its template; the copy under
// .github/workflows is owned by a person and is not read here.
func TestApplyJobSendsNoRouteReconcile(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	for _, file := range []string{"../../defaults/ci/github/workline-develop.yml"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				Steps []struct {
					Name string `yaml:"name"`
					Run  string `yaml:"run"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		runnerTemp := filepath.Join(dir, "runner-temp")
		if err := os.MkdirAll(filepath.Join(runnerTemp, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		calls := filepath.Join(dir, "calls")
		// The line answers every ask with the issue due and nothing else;
		// the forge is asked for nothing it must answer.
		writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\necho \"workline $*\" >> \""+calls+"\"\necho '{\"due\":[7],\"reviews\":[],\"summary\":\"reconcile: 62 open issues read\"}'\n")
		writeExec(t, filepath.Join(bin, "gh"), "#!/bin/bash\necho \"gh $*\" >> \""+calls+"\"\necho 1\n")
		writeExec(t, filepath.Join(bin, "git"), "#!/bin/bash\nexit 0\n")
		writeExec(t, filepath.Join(bin, "sleep"), "#!/bin/bash\nexit 0\n")
		steps := 0
		for _, s := range wf.Jobs["apply"].Steps {
			if s.Run == "" {
				continue
			}
			// The step that installs the engine downloads it from a
			// release; the stand-in above takes its place.
			if s.Name == "workline" {
				continue
			}
			steps++
			cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", s.Run)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"),
				"GITHUB_STEP_SUMMARY="+filepath.Join(dir, "summary"), "GITHUB_OUTPUT="+filepath.Join(dir, "output"),
				"GITHUB_PATH="+filepath.Join(dir, "path"), "RUNNER_TEMP="+runnerTemp, "WORKLINE_VERSION=v0.0.0",
				"GH_TOKEN=t", "ISSUE=7", "APP=", "GITHUB_REPOSITORY=o/r", "GITHUB_REF_NAME=main",
				"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: an apply step failed: %v\n%s", file, err, out)
			}
		}
		if steps == 0 {
			t.Fatalf("%s: the apply job has no shell step", file)
		}
		got, _ := os.ReadFile(calls)
		if n := strings.Count(string(got), "workline route reconcile"); n != 0 {
			t.Errorf("%s: the apply job sent %d `route reconcile` calls, want 0:\n%s", file, n, got)
		}
		// Its next step the loop's beat starts, not this job (#2444).
		if strings.Contains(string(got), "gh workflow run") {
			t.Errorf("%s: the apply job starts a run; the loop's beat alone starts the next step:\n%s", file, got)
		}
	}
}
