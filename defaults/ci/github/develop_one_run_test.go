package github

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// applyJobScripts reads the scripts of the run steps of the apply job in
// the develop workflow template the project ships.
func applyJobScripts(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("workline-develop.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	var scripts []string
	for _, s := range w.Jobs["apply"].Steps {
		if s.Run != "" {
			scripts = append(scripts, s.Run)
		}
	}
	if len(scripts) == 0 {
		t.Fatal("the apply job has no run step")
	}
	return scripts
}

// runApplyJobWhereNextStepIsDue runs each run step of the apply job, in
// order, with stubs for the tools: the line says issue 12's next step is
// due (twice, then nothing). It returns the calls the stubs recorded.
func runApplyJobWhereNextStepIsDue(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("jq is not installed")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(jq, filepath.Join(bin, "jq")); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, "calls")
	stubs := map[string]string{
		"gh":        "echo \"gh $*\" >> \"$CALLS\"\nexit 0\n",
		"git":       "exit 0\n",
		"sleep":     "exit 0\n",
		"tar":       "exit 0\n",
		"sha256sum": "exit 0\n",
		"curl":      "echo 'abc workline_linux_amd64.tar.gz'\nexit 0\n",
		"workline": "echo \"workline $*\" >> \"$CALLS\"\n" +
			"case \"$1\" in\n" +
			"route)\n" +
			"  echo x >> \"$CALLS.route\"\n" +
			"  if [ \"$(wc -l < \"$CALLS.route\")\" -le 2 ]; then echo '{\"due\":[12]}'; else echo '{}'; fi;;\n" +
			"esac\n" +
			"exit 0\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for i, body := range applyJobScripts(t) {
		script := filepath.Join(dir, "step"+string(rune('a'+i))+".sh")
		if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, sh, "-eo", "pipefail", script)
		cmd.Dir = dir
		cmd.Env = []string{
			"PATH=" + bin + ":/usr/bin:/bin",
			"CALLS=" + calls,
			"RUNNER_TEMP=" + dir,
			"GITHUB_PATH=" + filepath.Join(dir, "path"),
			"GITHUB_OUTPUT=" + filepath.Join(dir, "output"),
			"GITHUB_STEP_SUMMARY=" + filepath.Join(dir, "summary"),
			"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main",
			"GITHUB_REF_NAME=main",
			"WORKLINE_VERSION=v0",
			"GH_TOKEN=t", "APP=", "ISSUE=12",
		}
		_ = cmd.Run() // a step that fails does not hide the calls the others made
	}
	made, _ := os.ReadFile(calls)
	return string(made)
}

// One run for an issue's step
// Given an issue whose step falls due,
// When the line runs it,
// Then one run reads the line, proposes and applies the step, not
// several runs each reading cold: after the apply, the next step is not
// started as a run of its own (no `gh workflow run`).
func TestDevelopOneRunTakesAnIssuesSteps(t *testing.T) {
	made := runApplyJobWhereNextStepIsDue(t)
	for _, line := range strings.Split(made, "\n") {
		if strings.HasPrefix(line, "gh workflow run") {
			t.Errorf("the apply job started another run of the workflow for the next step: %q\ncalls:\n%s", line, made)
		}
	}
}

// Follow-on jobs chain
// Given the apply job that moved an issue to a state whose next step is due,
// When the workflow chains the next steps in the same run,
// Then propose-next and propose-last each wait on the previous apply's
// `next` output, each apply on its own propose's output, and only the last
// pair's apply (apply-last) carries LAST, the one that starts a run.
func TestDevelopFollowOnJobsAreChainedAndOnlyTheLastStartsARun(t *testing.T) {
	data, err := os.ReadFile("workline-develop.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			Needs   any               `yaml:"needs"`
			If      string            `yaml:"if"`
			Env     map[string]string `yaml:"env"`
			Outputs map[string]string `yaml:"outputs"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	chain := []struct {
		job, needs, last string
		gates            []string
	}{
		{"propose-next", "apply", "", []string{"needs.apply.result == 'success'", "needs.apply.outputs.next != ''"}},
		{"apply-next", "propose-next", "", []string{"needs.propose-next.outputs.proposed == 'true'"}},
		{"propose-last", "apply-next", "", []string{"needs.apply-next.result == 'success'", "needs.apply-next.outputs.next != ''"}},
		{"apply-last", "propose-last", "true", []string{"needs.propose-last.outputs.proposed == 'true'"}},
	}
	for _, c := range chain {
		j, ok := w.Jobs[c.job]
		if !ok {
			t.Errorf("the workflow has no job %s", c.job)
			continue
		}
		if needs, _ := j.Needs.(string); needs != c.needs {
			t.Errorf("%s needs %v, want %s", c.job, j.Needs, c.needs)
		}
		for _, g := range c.gates {
			if !strings.Contains(j.If, g) {
				t.Errorf("%s: its if %q lacks %q", c.job, j.If, g)
			}
		}
		if got := j.Env["LAST"]; got != c.last {
			t.Errorf("%s: env LAST = %q, want %q", c.job, got, c.last)
		}
	}
	for _, name := range []string{"apply", "apply-next"} {
		if w.Jobs[name].Outputs["next"] == "" {
			t.Errorf("%s gives no next output for the pair after it", name)
		}
		if v := w.Jobs[name].Env["LAST"]; v != "" {
			t.Errorf("%s carries LAST = %q: only apply-last may start a run", name, v)
		}
	}
}
