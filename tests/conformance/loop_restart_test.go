package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// A required check of the template restarts a dead loop: each of these
// workflows, run on a pull request, starts the loop when no loop run is
// alive (docs/tick.md#the-github-loop). The line's own copies are ported
// by a person: only the template is read here.
var restartingChecks = []string{
	"../../defaults/ci/github/workline.yml",
	"../../defaults/ci/github/workline-bounds.yml",
	"../../defaults/ci/github/workline-warn.yml",
}

var restartExpr = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)
var restartOutput = regexp.MustCompile(`outputs\.(\w+)\s*(==|!=)\s*'(\w+)'`)

// restartCalls runs, as GitHub does on a pull request (bash -e, the
// expressions of the event filled in), each step of the check workflow f
// that names the loop's workflow, in its jobs, with a gh that sees a loop
// run in progress (alive) or none, and a loop run started at once seen
// from then on. It returns the `gh workflow run` calls those steps sent;
// a workflow with no such step fails the test.
func restartCalls(t *testing.T, f string, alive bool) []string {
	t.Helper()
	for _, tool := range []string{"jq", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	data, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Env  map[string]string `yaml:"env"`
		Jobs map[string]struct {
			Needs any               `yaml:"needs"`
			If    string            `yaml:"if"`
			Env   map[string]string `yaml:"env"`
			Steps []loopStep        `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	dir := t.TempDir()
	bin, tmp, calls := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp"), filepath.Join(dir, "gh-calls")
	out := filepath.Join(tmp, "output")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(out, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ids, list, obj := "", "[]", `{"total_count":0,"workflow_runs":[]}`
	if alive {
		ids, list, obj = "99", `[{"databaseId":99}]`, `{"total_count":1,"workflow_runs":[{"id":99,"status":"in_progress"}]}`
	}
	writeExec(t, filepath.Join(bin, "gh"), fmt.Sprintf(`#!/bin/bash
if [ "$1 $2" = "workflow run" ]; then
  # The job has no checkout: the real gh finds the repository by -R alone.
  [[ " $* " == *" -R o/r "* ]] || { echo 'fatal: not a git repository' >&2; exit 1; }
  echo "$*" >> %[1]q; exit 0
fi
ids=%[2]q list=%[3]q obj=%[4]q
if [ -s %[1]q ]; then ids=99 list='[{"databaseId":99}]' obj='{"total_count":1,"workflow_runs":[{"id":99,"status":"in_progress"}]}'; fi
case "$*" in
  *--jq*|*" -q "*) echo "$ids" ;;
  "run list"*) echo "$list" ;;
  *) echo "$obj" ;;
esac
`, calls, ids, list, obj))
	vals := map[string]string{
		"github.repository": "o/r", "github.token": "tok", "secrets.GITHUB_TOKEN": "tok", "github.run_id": "42",
		"github.event.repository.default_branch": "main", "github.event.pull_request.number": "7",
		"github.base_ref": "main", "github.event.pull_request.base.ref": "main", "github.sha": "abc123",
		"github.event_name": "pull_request",
	}
	sub := func(s string) string {
		return restartExpr.ReplaceAllStringFunc(s, func(m string) string {
			for _, alt := range strings.Split(restartExpr.FindStringSubmatch(m)[1], "||") {
				alt = strings.TrimSpace(alt)
				if v, ok := vals[alt]; ok {
					return v
				}
				if lit := strings.Trim(alt, "'"); strings.HasPrefix(alt, "'") && lit != "" {
					return lit
				}
			}
			return ""
		})
	}
	// A condition on an output (a step's or a job's) is read from what the
		// steps before wrote; any other condition holds, as for a pull request.
	holds := func(cond string) bool {
		m := restartOutput.FindStringSubmatch(cond)
		if m == nil {
			return true
		}
		b, _ := os.ReadFile(out)
		got := ""
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, m[1]+"="); ok {
				got = v
			}
		}
		return (got == m[3]) == (m[2] == "==")
	}
	var names []string
	for n := range wf.Jobs {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		an, bn := wf.Jobs[a].Needs != nil, wf.Jobs[b].Needs != nil
		if an != bn {
			if an {
				return 1
			}
			return -1
		}
		return strings.Compare(a, b)
	})
	ran := 0
	for _, n := range names {
		j := wf.Jobs[n]
		if !holds(j.If) {
			continue
		}
		for _, s := range j.Steps {
			if !strings.Contains(s.Run, "workline-loop.yml") || !holds(s.If) {
				continue
			}
			ran++
			cmd := exec.Command("bash", "-e", "-c", sub(s.Run))
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp, "GITHUB_OUTPUT="+out,
				"GITHUB_STEP_SUMMARY="+filepath.Join(tmp, "summary"), "GITHUB_REPOSITORY=o/r", "GITHUB_RUN_ID=42",
				"GITHUB_EVENT_NAME=pull_request", "GITHUB_BASE_REF=main", "GITHUB_SHA=abc123", "GH_TOKEN=tok",
				"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
			for _, m := range []map[string]string{wf.Env, j.Env, s.Env} {
				for k, v := range m {
					cmd.Env = append(cmd.Env, k+"="+sub(v))
				}
			}
			if o, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s, job %s, step %q failed: %v\n%s", f, n, s.Name, err, o)
			}
		}
	}
	if ran == 0 {
		t.Fatalf("%s: no step in its jobs starts the loop or looks for a loop run (workline-loop.yml)", f)
	}
	b, _ := os.ReadFile(calls)
	var sent []string
	for _, line := range strings.Split(string(b), "\n") {
		if line != "" {
			sent = append(sent, line)
		}
	}
	return sent
}

// Restarted by a check
// Given no loop run alive,
// When a required check runs on any pull request,
// Then a loop run starts within that check's run: one `gh workflow run
// workline-loop.yml` on the default branch, from each of the template's
// required checks.
func TestCheckRestartsADeadLoop(t *testing.T) {
	for _, f := range restartingChecks {
		got := restartCalls(t, f, false)
		if len(got) != 1 || !strings.HasPrefix(got[0], "workflow run workline-loop.yml") ||
			(strings.Contains(got[0], "--ref") && !strings.Contains(got[0], "--ref main")) {
			t.Errorf("%s: with no loop run alive the check sent %q; want one `workflow run workline-loop.yml` on main", f, got)
		}
	}
}

// Not doubled
// Given a loop run alive,
// When 10 checks run in the same minute,
// Then no second loop runs, and no run waits behind it: none of them
// starts the loop.
func TestChecksStartNoSecondLoop(t *testing.T) {
	for _, f := range restartingChecks {
		for i := 1; i <= 10; i++ {
			if got := restartCalls(t, f, true); len(got) != 0 {
				t.Errorf("%s: check %d, a loop run alive, started the loop: %q", f, i, got)
			}
		}
	}
}

// After a stop
// Given the loop stopped after 10 failing beats (here 3, FAILS_MAX),
// When the next pull request check runs,
// Then the loop starts again: the stop says a check restarts it, and no
// run is alive, so each check starts the loop.
func TestStoppedLoopIsRestartedByTheNextCheck(t *testing.T) {
	f := "../../defaults/ci/github/workline-loop.yml"
	beat := loopStepNamed(t, readLoop(t, f), f, "The beat")
	dir := t.TempDir()
	bin, tmp := filepath.Join(dir, "bin"), filepath.Join(dir, "tmp")
	for _, d := range []string{bin, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExec(t, filepath.Join(bin, "workline"), "#!/bin/bash\n[ \"$2\" = --help ] && exit 0\necho 'forge down' >&2; exit 1\n")
	cmd := exec.Command("bash", "-e", "-c", beat.Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "RUNNER_TEMP="+tmp, "GITHUB_OUTPUT="+filepath.Join(tmp, "output"),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "BRANCH=main", "LOOP_MINUTES=60", "BEAT_SECONDS=0", "FAILS_MAX=3", "WORKLINE_VERSION=v0.0.0")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "failed 3 beats in a row: the loop stops") {
		t.Fatalf("a tick failing beat after beat does not stop the loop (err %v):\n%s", err, out)
	}
	stop := ""
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "the loop stops") {
			stop = strings.ToLower(line)
		}
	}
	if !strings.Contains(stop, "pull request") && !strings.Contains(stop, "check") {
		t.Errorf("the stop's message does not name the pull request check that restarts the loop: %q", stop)
	}
	// The stopped run is over: no loop run alive, the next check starts it.
	for _, c := range restartingChecks {
		if got := restartCalls(t, c, false); len(got) != 1 || !strings.HasPrefix(got[0], "workflow run workline-loop.yml") {
			t.Errorf("%s: after the loop stopped, the next check sent %q; want one `workflow run workline-loop.yml`", c, got)
		}
	}
}
