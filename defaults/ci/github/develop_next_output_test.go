package github

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runApplyJob runs each run step of the apply job, in order, with stubs
// for the tools: the line says issue 12's next step is due. last is the
// job's LAST, "" for apply and apply-next, "true" for apply-last. It
// returns the job's outputs (GITHUB_OUTPUT) and the gh calls made.
func runApplyJob(t *testing.T, last string) (output, calls string) {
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
	stubs := map[string]string{
		"gh":        "echo \"gh $*\" >> \"$CALLS\"\n",
		"git":       "",
		"sleep":     "",
		"tar":       "",
		"sha256sum": "",
		"curl":      "echo 'abc workline_linux_amd64.tar.gz'\n",
		"workline":  "[ \"$1\" = route ] && echo '{\"due\":[12]}'\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"exit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out := filepath.Join(dir, "output")
	for i, body := range applyJobScripts(t) {
		script := filepath.Join(dir, "step"+string(rune('a'+i))+".sh")
		if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		// Each step its own GITHUB_OUTPUT, as on a runner: the `next`
		// step's, the one the job's `next` output reads, is kept last.
		_ = os.Remove(out)
		cmd := exec.CommandContext(ctx, sh, "-eo", "pipefail", script)
		cmd.Dir = dir
		cmd.Env = []string{
			"PATH=" + bin + ":/usr/bin:/bin",
			"CALLS=" + filepath.Join(dir, "calls"),
			"RUNNER_TEMP=" + dir,
			"GITHUB_PATH=" + filepath.Join(dir, "path"),
			"GITHUB_OUTPUT=" + out,
			"GITHUB_STEP_SUMMARY=" + filepath.Join(dir, "summary"),
			"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main",
			"GITHUB_REF_NAME=main",
			"WORKLINE_VERSION=v0",
			"GH_TOKEN=t", "APP=", "ISSUE=12", "LAST=" + last,
		}
		_ = cmd.Run()
	}
	o, _ := os.ReadFile(out)
	c, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return string(o), string(c)
}

// The apply job hands the due step on to the run's next pair of jobs:
// its `next` step writes `issue=<n>` to its outputs, the value the job's
// `next` output reads and propose-next waits on.
func TestDevelopApplyHandsTheDueStepOn(t *testing.T) {
	output, calls := runApplyJob(t, "")
	if !strings.Contains("\n"+output, "\nissue=12\n") {
		t.Errorf("the apply job's next step wrote no issue=12 to its outputs: %q", output)
	}
	if strings.Contains(calls, "gh workflow run") {
		t.Errorf("the apply job started a run for a step its own run takes:\n%s", calls)
	}
}

// Past the run's last pair (LAST), apply-last starts the step's run and
// hands nothing on: no job follows it.
func TestDevelopApplyLastStartsTheDueStepsRun(t *testing.T) {
	output, calls := runApplyJob(t, "true")
	if !strings.Contains(calls, "gh workflow run workline-develop.yml --ref main -f issue=12") {
		t.Errorf("apply-last started no run for issue 12's due step:\n%s", calls)
	}
	if strings.Contains(output, "issue=") {
		t.Errorf("apply-last handed the step on, with no job after it: %q", output)
	}
}
