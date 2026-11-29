package github

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// quotaScript reads the script of workline-develop.yml's job quota, the
// template's: the step that runs again the runs GitHub's API quota killed.
func quotaScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("workline-develop.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	job, ok := w.Jobs["quota"]
	if !ok || len(job.Steps) != 1 || !strings.Contains(job.If, "inputs.reconcile == 'true'") {
		t.Fatalf("workline-develop.yml: no job quota of one step, run with the reconciler: %+v", job)
	}
	return job.Steps[0].Run
}

// judgedScript reads the script of workline-apply.yml's step "What the pull
// request's run proposed", the template's.
func judgedScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("workline-apply.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			Steps []struct {
				ID  string `yaml:"id"`
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	for _, s := range w.Jobs["apply"].Steps {
		if s.ID == "judged" {
			return s.Run
		}
	}
	t.Fatal("workline-apply.yml: no step judged in the job apply")
	return ""
}

// actionsLog is a step's log as `gh run view --log` prints it: the job,
// the step, a timestamp, then the step's script, shown as Actions shows
// it, and what it printed.
func actionsLog(script string, printed ...string) string {
	const at = "apply\tWhat the pull request's run proposed\t2026-11-28T13:33:01.1234567Z "
	var b strings.Builder
	for i, l := range strings.Split(strings.TrimRight(script, "\n"), "\n") {
		if i == 0 {
			b.WriteString(at + "##[group]Run " + l + "\n")
			continue
		}
		b.WriteString(at + "\x1b[36;1m" + l + "\x1b[0m\n")
	}
	b.WriteString(at + "##[endgroup]\n")
	for _, l := range printed {
		b.WriteString(at + l + "\n")
	}
	return b.String()
}

const (
	// How gh says GitHub refused a call for the quota (2026-11-28).
	ghQuota = "gh: API rate limit exceeded for installation. If you reach out to GitHub Support for help, please include the request ID (HTTP 403)"
	// How workline gives up on a reset too far off (2026-11-28).
	engineQuota = "workline: apply: GitHub: HTTP 403 (GitHub asks to wait (X-RateLimit-Reset: in 199 s), longer than workline waits (60 s): not tried again)"
	// How workline waits for a reset close enough: it went on.
	engineWaited = "workline: GitHub refuses calls for its rate (X-RateLimit-Reset: in 120 s): waiting for it"
)

// writeFiles writes each file of a map under a folder.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// runQuota runs the quota step as GitHub does (bash -eo pipefail) with a
// gh answering from the files of a folder.
//
// workline.yml's failed runs: 11 of #7 on its head; 12 of #8 whose head
// moved; 13 of #9 run twice; 14 of #10 failed on a test; 15 of #11,
// closed; 16 of #12 on its head, its re-run refused: all but 14 on the
// quota. workline-apply.yml's: 21 failed on the quota before it read its
// pull request; 22 of #13 run twice, the engine giving up on the quota;
// 23 run twice, naming no pull request; 24 of #14, failed on a patch,
// its log holding the step's script and a wait for the reset that went
// on. It returns the step's log and gh's calls.
func runQuota(t *testing.T, left string, commented bool) (string, string) {
	t.Helper()
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake")
	apply := judgedScript(t)
	run := func(id string) string { return "https://github.com/o/r/actions/runs/" + id }
	files := map[string]string{
		"runs/workline.yml": strings.Join([]string{
			"11 1 pull_request aaa " + run("11"),
			"12 1 pull_request bbb " + run("12"),
			"13 2 pull_request ccc " + run("13"),
			"14 1 pull_request ddd " + run("14"),
			"15 1 pull_request fff " + run("15"),
			"16 1 pull_request ggg " + run("16"),
		}, "\n") + "\n",
		"runs/workline-apply.yml": strings.Join([]string{
			"21 1 workflow_run hhh " + run("21"),
			"22 2 workflow_run iii " + run("22"),
			"23 2 workflow_run jjj " + run("23"),
			"24 1 workflow_run kkk " + run("24"),
		}, "\n") + "\n",
		"logs/11": actionsLog("workline route merge-request", ghQuota, "##[error]Process completed with exit code 1."),
		"logs/12": actionsLog("workline route merge-request", ghQuota),
		"logs/13": actionsLog("workline route merge-request", engineQuota),
		"logs/14": actionsLog("go test ./...", "--- FAIL: TestSomething", "##[error]Process completed with exit code 1."),
		"logs/15": actionsLog("workline route merge-request", ghQuota),
		"logs/16": actionsLog("workline route merge-request", ghQuota),
		"logs/21": actionsLog(apply, ghQuota, "##[error]GitHub's API quota spent, its reset in 900 s: not tried again"),
		"logs/22": actionsLog(apply, "workline: the run of pull request #13", engineQuota),
		"logs/23": actionsLog(apply, engineQuota),
		"logs/24": actionsLog(apply, "workline: the run of pull request #14", engineWaited,
			"workline: apply: the patch of src/a.go does not apply", "##[error]Process completed with exit code 1."),
		"prs/11": "7\n", "prs/12": "8\n", "prs/13": "9\n", "prs/14": "10\n", "prs/15": "11\n", "prs/16": "12\n",
		"states/7": "OPEN aaa\n", "states/8": "OPEN eee\n", "states/9": "OPEN ccc\n", "states/10": "OPEN ddd\n",
		"states/11": "CLOSED fff\n", "states/12": "OPEN ggg\n", "states/13": "OPEN zzz\n", "states/14": "OPEN yyy\n",
		"refused/16": "",
	}
	if commented {
		files["comments/9"] = "earlier: " + run("13") + " said\n"
	}
	writeFiles(t, fake, files)
	gh := `#!/bin/sh
echo "gh $*" >> "$CALLS"
case "$*" in
  "api rate_limit"*) echo "$LEFT 5000 1800000000" ;;
  "run list --workflow "*) [ ! -f "$FAKE/runs/$4" ] || cat "$FAKE/runs/$4" ;;
  "run view "*" --log") cat "$FAKE/logs/$3" ;;
  "run rerun "*) [ ! -f "$FAKE/refused/$3" ] || { echo "HTTP 403: refused" >&2; exit 1; } ;;
  "api repos/o/r/actions/runs/"*) cat "$FAKE/prs/${2##*/}" ;;
  "pr view "*" --json state,headRefOid"*) cat "$FAKE/states/$3" ;;
  "pr view "*" --json comments"*) [ ! -f "$FAKE/comments/$3" ] || cat "$FAKE/comments/$3" ;;
esac
exit 0
`
	writeFiles(t, dir, map[string]string{"bin/gh": gh, "quota.sh": quotaScript(t)})
	if err := os.Chmod(filepath.Join(dir, "bin", "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, "calls")
	cmd := exec.Command(sh, "--noprofile", "--norc", "-eo", "pipefail", filepath.Join(dir, "quota.sh"))
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + filepath.Join(dir, "bin") + ":/usr/bin:/bin",
		"CALLS=" + calls, "FAKE=" + fake, "LEFT=" + left,
		"GITHUB_STEP_SUMMARY=" + filepath.Join(dir, "summary"),
		"GH_TOKEN=t", "GH_REPO=o/r", "HOURS=6",
		"WORKFLOWS=workline.yml workline-warn.yml workline-apply.yml",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the step failed: %v\n%s", err, out)
	}
	made, _ := os.ReadFile(calls)
	return string(out), string(made)
}

// commented says whether gh was asked to comment on a pull request, its
// comment naming the quota and holding a text.
func commented(calls, pr, why string) bool {
	for _, line := range strings.Split(calls, "\n") {
		if strings.HasPrefix(line, "gh pr comment "+pr+" ") && strings.Contains(line, "API quota") && strings.Contains(line, why) {
			return true
		}
	}
	return false
}

// Killed, then re-run; said when not re-run (#2377)
// Given pull requests' runs that failed on GitHub's API quota,
// When the reconciler runs after the quota's reset,
// Then the run on its head, tried once, is started again, its log saying
// why; a run whose head moved, that was run again already or whose re-run
// GitHub refused is said on its pull request, naming the quota; a run that
// failed on a test, or of a closed pull request, is left.
func TestQuotaKilledRunIsRunAgainOrSaid(t *testing.T) {
	out, calls := runQuota(t, "4000", false)
	for _, r := range []struct{ id, said string }{{"11", "run 11 of #7"}, {"21", "run 21"}} {
		if !strings.Contains(calls, "gh run rerun "+r.id+" --failed") {
			t.Errorf("run %s, failed on the quota, tried once: not started again; gh calls:\n%s", r.id, calls)
		}
		if !strings.Contains(out, r.said+" failed on GitHub's API quota: started again") {
			t.Errorf("the log does not say why run %s is started again:\n%s", r.id, out)
		}
	}
	for _, n := range []string{"12", "13", "14", "15", "22", "23", "24"} {
		if strings.Contains(calls, "gh run rerun "+n+" ") {
			t.Errorf("run %s started again; gh calls:\n%s", n, calls)
		}
	}
	for _, c := range []struct{ pr, why string }{
		{"8", "its head moved on"}, {"9", "its tries spent"},
		{"12", "GitHub refused to start it again"}, {"13", "its tries spent"},
	} {
		if !commented(calls, c.pr, c.why) {
			t.Errorf("#%s: no comment naming the quota and why (%s); gh calls:\n%s", c.pr, c.why, calls)
		}
	}
	for _, pr := range []string{"7", "10", "11", "14"} {
		if strings.Contains(calls, "gh pr comment "+pr+" ") {
			t.Errorf("a comment on #%s: re-run, failed on a test or closed; gh calls:\n%s", pr, calls)
		}
	}
	if !strings.Contains(out, "run 23 failed on GitHub's API quota, not started again: its tries spent") ||
		!strings.Contains(out, "names no pull request") {
		t.Errorf("run 23, naming no pull request, not said in the log:\n%s", out)
	}
}

// An apply run that failed for another reason, its log holding the apply
// step's script and a wait for the quota's reset that went on: neither
// started again nor said (the owner's review of #2418).
func TestQuotaNotMatchedOnAStepsScript(t *testing.T) {
	out, calls := runQuota(t, "4000", false)
	if strings.Contains(calls, "gh run rerun 24") || strings.Contains(calls, "gh pr comment 14") || strings.Contains(out, "run 24") {
		t.Errorf("run 24, failed on a patch, taken as killed by the quota; gh calls:\n%s\nlog:\n%s", calls, out)
	}
}

// Said once: a run already said on its pull request is not said again.
func TestQuotaKilledRunSaidOnce(t *testing.T) {
	_, calls := runQuota(t, "4000", true)
	if strings.Contains(calls, "gh pr comment 9 ") {
		t.Errorf("run 13 said again on #9; gh calls:\n%s", calls)
	}
}

// The quota still low: nothing read nor run again, said; the next
// reconcile reads again.
func TestQuotaStillLowLeavesTheRuns(t *testing.T) {
	out, calls := runQuota(t, "12", false)
	if strings.Contains(calls, "gh run ") || !strings.Contains(out, "still low") {
		t.Errorf("the quota still low: gh calls:\n%s\nlog:\n%s", calls, out)
	}
}

// runJudged runs the apply job's step "What the pull request's run
// proposed" as GitHub does, its first artifacts' read refused `refused`
// times for the quota, GitHub's quota reset `reset` s away. It returns the
// step's log, gh's calls and whether it failed.
func runJudged(t *testing.T, refused int, reset int64) (string, string, bool) {
	t.Helper()
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	dir := t.TempDir()
	gh := `#!/bin/sh
echo "gh $*" >> "$CALLS"
case "$*" in
  "api rate_limit"*) echo $(( $(date +%s) + RESET )) ;;
  "api repos/o/r/actions/runs/5/artifacts"*)
    n=$(cat "$DIR/tries" 2>/dev/null || echo 0); echo $((n + 1)) > "$DIR/tries"
    if [ "$n" -lt "$REFUSED" ]; then echo "` + ghQuota + `" >&2; exit 1; fi ;;
esac
exit 0
`
	writeFiles(t, dir, map[string]string{"bin/gh": gh, "judged.sh": judgedScript(t)})
	if err := os.Chmod(filepath.Join(dir, "bin", "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, "--noprofile", "--norc", "-eo", "pipefail", filepath.Join(dir, "judged.sh"))
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + filepath.Join(dir, "bin") + ":/usr/bin:/bin",
		"CALLS=" + filepath.Join(dir, "calls"), "DIR=" + dir,
		"REFUSED=" + strconv.Itoa(refused), "RESET=" + strconv.FormatInt(reset, 10),
		"RUNNER_TEMP=" + dir, "GITHUB_OUTPUT=" + filepath.Join(dir, "output"),
		"GITHUB_REPOSITORY=o/r", "GH_TOKEN=t", "RUN=5",
	}
	out, err := cmd.CombinedOutput()
	made, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return string(out), string(made), err != nil
}

// The apply step's call refused for the quota, its reset a second away:
// waited for, said, and the call made again; the step goes on.
func TestApplyStepWaitsForTheQuotasReset(t *testing.T) {
	start := time.Now()
	out, calls, failed := runJudged(t, 1, 0)
	if failed || strings.Count(calls, "/artifacts") != 2 || !strings.Contains(out, "waiting") ||
		!strings.Contains(out, "nothing proposed") {
		t.Errorf("a reset close by: failed %v; gh calls:\n%s\nlog:\n%s", failed, calls, out)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("waited %s for a reset a second away", d)
	}
}

// The apply step's call refused for the quota, its reset past 5 minutes:
// not tried again, the step failed with gh's own line in its log, the one
// the reconciler's job quota reads to run it again.
func TestApplyStepFailsOnAQuotaResetFarOff(t *testing.T) {
	out, calls, failed := runJudged(t, 1, 900)
	if !failed || strings.Count(calls, "/artifacts") != 1 || !strings.Contains(out, ghQuota) ||
		!strings.Contains(out, "not tried again") || strings.Contains(out, "waiting") {
		t.Errorf("a reset 900 s away: failed %v; gh calls:\n%s\nlog:\n%s", failed, calls, out)
	}
}
