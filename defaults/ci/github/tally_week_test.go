package github

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/engine"
)

// sampleWeekArtifact is one artifact of the repository's list, and the
// tally row its zip holds.
type sampleWeekArtifact struct {
	id      int
	name    string
	created string
	expired bool
	fork    bool
	run     string // the run folder named in its tally row
	fresh   int    // the fresh tokens of that row
}

// sampleWeekArtifacts: the week 2026-W48 (Monday 2026-11-23 00:00 UTC up
// to Monday 2026-11-30 00:00 UTC) has the tallies 1 to 5, on the five jobs'
// names, the first at the Monday's 00:00 and the last a second before the
// Sunday's end. The others are not the week's: the Sunday before, the week
// before, the sample's own after it; or are left out as they are today
// (an expired one, a fork's).
func sampleWeekArtifacts() []sampleWeekArtifact {
	return []sampleWeekArtifact{
		{1, "workline-tally-propose-1", "2026-11-23T00:00:00Z", false, false, "20261123T000000.000000000-propose", 100},
		{2, "workline-tally-review-1", "2026-11-25T14:30:00Z", false, false, "20261125T142500.000000000-reviewer", 200},
		{3, "workline-tally-warn-1", "2026-11-27T09:00:00Z", false, false, "20261127T085500.000000000-reviewer", 300},
		{4, "workline-tally-curator-1", "2026-11-28T18:00:00Z", false, false, "20261128T175500.000000000-curator", 400},
		{5, "workline-tally-read-1", "2026-11-29T23:59:59Z", false, false, "20261129T235000.000000000-sample", 500},
		{6, "workline-tally-propose-1", "2026-11-22T23:59:59Z", false, false, "20261122T235000.000000000-propose", 7},
		{7, "workline-tally-review-1", "2026-11-16T10:00:00Z", false, false, "20261116T095500.000000000-reviewer", 7},
		{8, "workline-tally-read-1", "2026-11-30T05:50:00Z", false, false, "20261130T054400.000000000-sample", 7},
		{9, "workline-tally-curator-1", "2026-11-26T10:00:00Z", true, false, "20261126T095500.000000000-curator", 9000},
		{10, "workline-tally-propose-1", "2026-11-26T11:00:00Z", false, true, "20261126T105500.000000000-propose", 9000},
	}
}

var sampleWeekExpr = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)

// gatherSampleWeekTallies runs, as GitHub runs it (bash -eo pipefail), the
// step "The line's tallies, from its jobs' artifacts" of the sample
// template, with a `gh` that lists arts through the step's own --jq and
// serves each one's zip, an `unzip` that prints it, and a `date` that
// says it is `now` (a GNU date expression, in UTC) instead of the
// machine's time. The `week` input is week ("" for none). It returns the
// ids of the artifacts downloaded, sorted, and the runs folder it
// gathered the tallies into.
func gatherSampleWeekTallies(t *testing.T, week, now string, arts []sampleWeekArtifact) ([]string, string) {
	t.Helper()
	for _, tool := range []string{"bash", "jq", "date"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	realDate, _ := exec.LookPath("date")
	data, err := os.ReadFile("workline-sample.yml")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string         `yaml:"name"`
				Run  string         `yaml:"run"`
				Env  map[string]any `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	const stepName = "The line's tallies, from its jobs' artifacts"
	var script string
	var env map[string]any
	for _, j := range w.Jobs {
		for _, s := range j.Steps {
			if s.Name == stepName {
				script, env = s.Run, s.Env
			}
		}
	}
	if script == "" {
		t.Fatalf("workline-sample.yml: the step %q was not found", stepName)
	}

	dir := t.TempDir()
	bin, work, temp := filepath.Join(dir, "bin"), filepath.Join(dir, "work"), filepath.Join(dir, "temp")
	zips, runs := filepath.Join(dir, "zips"), filepath.Join(dir, "runs")
	for _, d := range []string{bin, work, temp, zips} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var list []map[string]any
	for _, a := range arts {
		head := 1
		if a.fork {
			head = 2
		}
		list = append(list, map[string]any{
			"id": a.id, "name": a.name, "expired": a.expired, "created_at": a.created,
			"workflow_run": map[string]any{"head_repository_id": head, "repository_id": 1},
		})
		row := fmt.Sprintf("{\"run\":%q,\"calls\":1,\"fresh\":%d}\n", a.run, a.fresh)
		if err := os.WriteFile(filepath.Join(zips, fmt.Sprint(a.id)), []byte(row), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	listJSON, _ := json.Marshal(map[string]any{"total_count": len(list), "artifacts": list})
	listFile, downloads := filepath.Join(dir, "list.json"), filepath.Join(dir, "downloads")
	if err := os.WriteFile(listFile, listJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	stubs := map[string]string{
		"gh": `#!/bin/bash
[ "$1" = api ] || exit 0
expr=
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
  case "${args[i]}" in --jq|-q) expr="${args[i+1]}" ;; esac
done
for a in "$@"; do
  case "$a" in
    */artifacts/*/zip) id=${a%/zip}; id=${id##*/}; echo "$id" >> "$DOWNLOADS"; cat "$ZIPS/$id"; exit $? ;;
  esac
done
for a in "$@"; do
  case "$a" in
    */actions/artifacts|*/actions/artifacts\?*)
      if [ -n "$expr" ]; then jq -r "$expr" "$LIST"; else cat "$LIST"; fi
      exit $? ;;
  esac
done
exit 0
`,
		"unzip": "#!/bin/bash\ncat \"$2\"\n",
		"date": `#!/bin/bash
expr=; have=0; rest=()
while [ $# -gt 0 ]; do
  case "$1" in
    -d) have=1; expr=$2; shift 2 ;;
    --date=*) have=1; expr=${1#--date=}; shift ;;
    *) rest+=("$1"); shift ;;
  esac
done
if [ $have = 0 ]; then expr=$NOW
elif [[ $expr != @* && ! $expr =~ [0-9]{4}-[0-9]{2}-[0-9]{2} ]]; then expr="$NOW $expr"; fi
exec "$REAL_DATE" "${rest[@]}" -d "$expr"
`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	resolve := func(v string) string {
		return sampleWeekExpr.ReplaceAllStringFunc(v, func(m string) string {
			switch expr := sampleWeekExpr.FindStringSubmatch(m)[1]; {
			case strings.Contains(expr, "inputs.week"):
				return week
			case expr == "github.token":
				return "t"
			case expr == "github.repository":
				return "o/r"
			case expr == "github.workspace":
				return work
			case expr == "runner.temp":
				return temp
			}
			return ""
		})
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", resolve(script))
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"),
		"LIST="+listFile, "ZIPS="+zips, "DOWNLOADS="+downloads, "NOW="+now, "REAL_DATE="+realDate,
		"TZ=UTC", "WEEK=", "RUNNER_TEMP="+temp, "WORKLINE_RUNS_DIR="+runs, "GITHUB_WORKSPACE="+work,
		"GITHUB_REPOSITORY=o/r", "GH_TOKEN=t")
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+resolve(fmt.Sprint(v)))
	}
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the step failed: %v\n%s", err, said)
	}
	got, _ := os.ReadFile(downloads)
	ids := strings.Fields(string(got))
	sort.Strings(ids)
	return ids, runs
}

// Only the week
// Given tallies kept from the last 14 days (the week 2026-W48 asked
// for, with tallies the Sunday before it, the week before it and the
// Monday after it),
// When the Monday sample samples last week,
// Then it downloads only the tallies created from that week's Monday
// 00:00 UTC to its Sunday 24:00 UTC: tallies 1 to 5, none of the others.
// It runs the sample template's step.
func TestSampleDownloadsOnlyTheSampledWeek(t *testing.T) {
	got, _ := gatherSampleWeekTallies(t, "2026-W48", "2026-11-30 08:07:00 UTC", sampleWeekArtifacts())
	if want := []string{"1", "2", "3", "4", "5"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the tallies downloaded are artifacts %v, want only the week's %v", got, want)
	}
}

// The same tokens
// Given the same week sampled before and after the change,
// When its weekly comment is written,
// Then the week's tokens it reports are the same: the tallies gathered,
// counted as the engine counts them over the week, hold the 5 runs and
// the 1500 fresh tokens of the week's tallies, as they did when every
// tally was downloaded.
func TestSampleWeeksTokensAreUnchanged(t *testing.T) {
	_, runs := gatherSampleWeekTallies(t, "2026-W48", "2026-11-30 08:07:00 UTC", sampleWeekArtifacts())
	rows, err := engine.Tallies(runs)
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	runCount, fresh := 0, 0
	for _, r := range rows {
		if at := r.Started(); at.Before(from) || !at.Before(to) {
			continue
		}
		runCount++
		fresh += r.Fresh
	}
	if runCount != 5 || fresh != 1500 {
		t.Errorf("the week's tokens: %d runs, %d fresh tokens, want 5 runs, 1500", runCount, fresh)
	}
}

// A late Monday
// Given the sample starting hours late, as at 08:07 UTC on 2026-11-30,
// When it gathers the tallies, with no week asked for,
// Then every tally of the sampled week is still there: the last whole
// week is 2026-W48, and its tallies 1 to 5 are the ones downloaded,
// the first made on its Monday at 00:00 UTC included.
func TestSampleStartedLateOnMondayGathersTheWholeWeek(t *testing.T) {
	got, _ := gatherSampleWeekTallies(t, "", "2026-11-30 08:07:00 UTC", sampleWeekArtifacts())
	if want := []string{"1", "2", "3", "4", "5"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("at 08:07 UTC on 2026-11-30 the tallies downloaded are artifacts %v, want the whole week's %v", got, want)
	}
}
