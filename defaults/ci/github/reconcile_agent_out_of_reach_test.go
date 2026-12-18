package github

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// reconcileScript reads the script of the reconcile job's step that runs
// `workline route reconcile`.
func reconcileScript(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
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
		t.Fatalf("%s: %v", file, err)
	}
	for _, s := range w.Jobs["reconcile"].Steps {
		if strings.Contains(s.Run, "workline route reconcile") {
			return s.Run
		}
	}
	t.Fatalf("%s: no step of the job reconcile runs `workline route reconcile`", file)
	return ""
}

// The last reconcile started at 10:58 and ended at 11:00.
const lastReconciles = `{"workflow_runs": [
  {"display_title": "workline develop reconcile", "conclusion": "success", "run_started_at": "2026-12-18T10:58:00Z", "updated_at": "2026-12-18T11:00:00Z"},
  {"display_title": "workline develop reconcile", "conclusion": "success", "run_started_at": "2026-12-18T09:58:00Z", "updated_at": "2026-12-18T10:00:00Z"}
]}`

// A step of a run's job: the agent out of reach, failed.
const outOfReachJobs = `{"jobs": [{"name": "propose", "steps": [
  {"name": "The issue line (proposals only)", "conclusion": "success"},
  {"name": "The agent out of reach", "conclusion": "failure"},
  {"name": "Verdict", "conclusion": "skipped"}]}]}`

// Another cause: the verdict failed, the agent was reached.
const otherJobs = `{"jobs": [{"name": "propose", "steps": [
  {"name": "The agent out of reach", "conclusion": "skipped"},
  {"name": "Verdict", "conclusion": "failure"}]}]}`

type failedRun struct {
	id, created, title, jobs string
}

// dueAll is what the engine finds due: issues #5 and #7, the round of
// !12 and the answer on branch b.
const dueAll = `{"due": [5, 7], "reviews": [{"id": 12}], "answers": [{"branch": "b"}]}`

// runReconcile runs the reconcile step's script with a gh that serves the
// runs given, the failed ones on two pages, and a workline that finds due
// what due says. It returns what was started, the step's summary and the
// gh api calls.
func runReconcile(t *testing.T, file, due string, page1, page2 []failedRun) (started, summary, calls string) {
	t.Helper()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	page := func(runs []failedRun) string {
		var b strings.Builder
		b.WriteString(`{"workflow_runs": [`)
		for i, r := range runs {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"id": ` + r.id + `, "created_at": "` + r.created + `", "display_title": "` + r.title + `"}`)
			write("jobs-"+r.id+".json", r.jobs, 0o644)
		}
		return b.String() + "]}\n"
	}
	write("reconciles.json", lastReconciles, 0o644)
	// gh --paginate --jq runs the expression on each page.
	write("failed-page1.json", page(page1), 0o644)
	write("failed.json", page(page1)+page(page2), 0o644)
	write("bin/gh", `#!/bin/bash
jqx= pag=
args=("$@")
for ((i = 0; i < $#; i++)); do
  case "${args[i]}" in --jq) jqx=${args[i+1]};; --paginate) pag=1;; esac
done
case "$1 $2" in
  "run list") exit 0;;
  "workflow run") echo "${*:3}" >> "$DIR/started"; exit 0;;
  api*) echo "$2" >> "$DIR/calls";;
  *) exit 0;;
esac
case "$2" in
  *"/workflows/"*"event="*) f=reconciles.json;;
  *"status=failure"*) f=failed-page1.json; [ -z "$pag" ] || f=failed.json;;
  */jobs*) id=${2#*/runs/}; f=jobs-${id%%/*}.json;;
esac
exec jq -r "$jqx" "$DIR/$f"
`, 0o755)
	write("due.out", due, 0o644)
	write("bin/workline", "#!/bin/sh\ncat \"$DIR/due.out\"\n", 0o755)
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", reconcileScript(t, file))
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + bin + ":" + os.Getenv("PATH"), "DIR=" + dir, "HOME=" + dir,
		"GITHUB_STEP_SUMMARY=" + filepath.Join(dir, "summary"), "GH_TOKEN=t",
		"GITHUB_REPOSITORY=o/r", "GITHUB_REF_NAME=main",
		"GITHUB_WORKFLOW_REF=o/r/.github/workflows/workline-develop.yml@refs/heads/main",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: the step failed: %v\n%s", file, err, out)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	return read("started"), read("summary"), read("calls")
}

// One try a beat
// Given issues #5 and #7 due, a round and an answer due, and a run that
// failed since the last reconcile on the agent out of reach, on the
// second page of the failed runs,
// When the reconcile runs,
// Then it starts the round alone, first as the engine counts it, and
// says the others wait.
func TestReconcileTriesAnAgentOutOfReachOnce(t *testing.T) {
	for _, file := range developWorkflows {
		t.Run(file, func(t *testing.T) {
			started, summary, calls := runReconcile(t, file, dueAll,
				[]failedRun{{"100", "2026-12-18T10:59:00Z", "workline develop #9", otherJobs}},
				[]failedRun{{"101", "2026-12-18T10:59:30Z", "workline develop #5", outOfReachJobs}})
			if started != "workline-develop.yml --ref main -f pull-request=12\n" {
				t.Errorf("started:\n%s\nwant !12 alone", started)
			}
			for _, want := range []string{"#5: waits, the agent out of reach (run 101); this beat's try is !12", "#7: waits", "b: its answer waits"} {
				if !strings.Contains(summary, want) {
					t.Errorf("the summary lacks %q:\n%s", want, summary)
				}
			}
			// The failed runs read since the last reconcile started.
			if !strings.Contains(calls, "status=failure&created=%3E%3D2026-12-18T10:58:00Z&") {
				t.Errorf("the failed runs not read since 10:58, the last reconcile's start:\n%s", calls)
			}
		})
	}
}

// A failure of another cause, and the last beat's own try
// Given #5's run, started by the last reconcile, and #9's failed on
// another cause than the agent,
// When the reconcile runs,
// Then it starts everything due, as usual.
func TestReconcileStartsAllAfterAnotherFailure(t *testing.T) {
	for _, file := range developWorkflows {
		t.Run(file, func(t *testing.T) {
			started, _, _ := runReconcile(t, file, dueAll,
				[]failedRun{{"100", "2026-12-18T10:59:00Z", "workline develop #9", otherJobs},
					{"103", "2026-12-18T10:59:10Z", "workline develop #5", otherJobs}}, nil)
			for _, want := range []string{"-f issue=5", "-f issue=7", "-f pull-request=12", "workline-answer.yml --ref main -f branch=b"} {
				if !strings.Contains(started, want) {
					t.Errorf("not started: %s\n%s", want, started)
				}
			}
		})
	}
}

// One try an issue a beat
// Given #7's run, failed after the last reconcile ended,
// When the reconcile runs,
// Then #7 waits for the next one, #5 starts.
func TestReconcileHoldsAnIssueFailedSinceTheLast(t *testing.T) {
	for _, file := range developWorkflows {
		t.Run(file, func(t *testing.T) {
			started, summary, _ := runReconcile(t, file, dueAll,
				[]failedRun{{"102", "2026-12-18T11:20:00Z", "workline develop #7", otherJobs}}, nil)
			if !strings.Contains(started, "-f issue=5") || strings.Contains(started, "-f issue=7") {
				t.Errorf("started:\n%s\nwant #5, not #7", started)
			}
			if !strings.Contains(summary, "#7: a run of it failed since the last reconcile") {
				t.Errorf("#7's wait not said:\n%s", summary)
			}
		})
	}
}

// The try goes to a run that asks the agent
// Given #3 due first, its run asking no agent (a block the line writes),
// #5 and #7 due after it, their steps asking the agent, no round, and a
// run that failed since the last reconcile on the agent out of reach,
// When the reconcile runs,
// Then it starts #5 alone, the first that asks the agent: #3's run would
// pass with no call, and the next reconcile would start them all.
func TestReconcileTriesTheAgentOnARunThatAsksIt(t *testing.T) {
	for _, file := range developWorkflows {
		t.Run(file, func(t *testing.T) {
			started, summary, _ := runReconcile(t, file, `{"due": [3, 5, 7], "no-agent": [3]}`,
				[]failedRun{{"101", "2026-12-18T10:59:30Z", "workline develop #5", outOfReachJobs}}, nil)
			if started != "workline-develop.yml --ref main -f issue=5\n" {
				t.Errorf("started:\n%s\nwant #5 alone", started)
			}
			for _, want := range []string{"#3: waits, the agent out of reach (run 101); its run asks no agent", "#7: waits, the agent out of reach (run 101); this beat's try is #5"} {
				if !strings.Contains(summary, want) {
					t.Errorf("the summary lacks %q:\n%s", want, summary)
				}
			}
		})
	}
}
