package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// GitLab: past the 64 files of test ids it reads, a flood's guard, the
// job's log says how many there were; it reads the first 64.
func TestGitLabTestIDsPastTheGuardSaid(t *testing.T) {
	top := readGitLab(t)
	anchored, _ := top[".workline:ids"].([]any)
	if len(anchored) != 1 {
		t.Fatalf("GitLab: .workline:ids is not one line: %v", anchored)
	}
	bin, store := t.TempDir(), t.TempDir()
	var index strings.Builder
	for i := range 70 {
		fmt.Fprintf(&index, "%064x.json\n", i)
	}
	if err := os.WriteFile(filepath.Join(store, "index"), []byte(index.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	// curl: the index on standard output, any file written as {}.
	fake := "#!/bin/sh\nout=\nwhile [ $# -gt 0 ]; do case $1 in -o) out=$2; shift ;; --header) shift ;; esac; shift; done\n" +
		"if [ -n \"$out\" ]; then echo '{}' > \"$out\"; else cat \"$STORE/index\"; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.Command("sh", "-ec", fmt.Sprint(anchored[0])+"\nids main workline:develop:propose")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STORE=" + store,
		"CI_API_V4_URL=https://gitlab.invalid/api/v4", "CI_PROJECT_ID=1", "CI_JOB_TOKEN=job"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ids: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "kept 70 files of test ids, the first 64 read") {
		t.Errorf("GitLab: the test ids past 64 are not said:\n%s", out)
	}
	if got, _ := os.ReadDir(filepath.Join(dir, ".workline-test-ids")); len(got) != 64 {
		t.Errorf("GitLab: %d files of test ids read, want 64", len(got))
	}
}

// GitHub, a fork's report past what a comment holds: the comment ends
// saying the rest is in the run's artifact, with its link.
func TestForkReportPastACommentSaid(t *testing.T) {
	wf := readWorkflow(t, "../../defaults/ci/github/workline-fork.yml")
	var script string
	var env map[string]string
	for _, j := range wf.Jobs {
		for _, s := range j.Steps {
			if strings.Contains(s.Run, "workline:fork-report") {
				script, env = s.Run, s.Env
			}
		}
	}
	if script == "" {
		t.Fatal("workline-fork.yml: no step comments the report")
	}
	if env["RUN"] != "${{ github.event.workflow_run.html_url }}" {
		t.Errorf("workline-fork.yml: the comment step is not given its run's link: %q", env["RUN"])
	}
	bin := t.TempDir()
	// gh: the pull request's head; the comment's body kept.
	fake := "#!/bin/sh\ncase \"$*\" in *pulls/*) echo abc ;; *-F\\ body=@body.md*) cp body.md \"$OUT\" ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	// post runs the step on a report ("": none) and gives the comment.
	post := func(report string) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "report"), 0o755); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{"number": "7"}
		if report != "" {
			files["report.md"] = report
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, "report", name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		posted := filepath.Join(dir, "posted")
		cmd := exec.Command("bash", "-ec", script)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "OUT=" + posted,
			"HEAD=abc", "RUN=https://github.invalid/o/r/actions/runs/9", "GITHUB_REPOSITORY=o/r"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the comment step: %v\n%s", err, out)
		}
		body, err := os.ReadFile(posted)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	const note = "the rest is in the `workline-report` artifact of [its run](https://github.invalid/o/r/actions/runs/9)"
	if body := post(strings.Repeat("a line of the report\n", 4000)); !strings.Contains(body, note) {
		t.Errorf("workline-fork.yml: a report past a comment's size is cut unsaid:\n%s", body[len(body)-300:])
	}
	if body := post(""); strings.Contains(body, "runs past what a comment holds") {
		t.Errorf("workline-fork.yml: no report, said past a comment's size:\n%s", body)
	}
}
