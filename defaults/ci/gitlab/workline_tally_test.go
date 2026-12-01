package gitlab

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// gathered is the pattern of the job names whose tally the weekly sample
// gathers (the `.workline:tallies` step's jq test).
func gathered(t *testing.T) *regexp.Regexp {
	t.Helper()
	block := strings.Join(jobBlock(t, ".workline:tallies"), "\n")
	m := regexp.MustCompile(`\.name \| test\("([^"]+)"\)`).FindStringSubmatch(block)
	if m == nil {
		t.Fatal("the pattern of the jobs whose tally is gathered was not found")
	}
	re, err := regexp.Compile(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return re
}

// proposersOfTally are the propose jobs whose apply job keeps a tally.
func proposersOfTally(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("workline.gitlab-ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var proposers []string
	for _, line := range strings.Split(string(data), "\n") {
		m := regexp.MustCompile(`^(workline:(?:[a-z-]+:)*)apply:`).FindStringSubmatch(line)
		if m == nil {
			continue
		}
		apply := strings.Join(jobBlock(t, m[1]+"apply"), "\n")
		if !strings.Contains(apply, "*tally") {
			continue
		}
		propose := m[1] + "propose"
		if regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(propose) + `:`).Match(data) {
			proposers = append(proposers, propose)
		}
	}
	if len(proposers) == 0 {
		t.Fatal("no propose job whose apply job keeps a tally found")
	}
	return proposers
}

// GitLab cancelled pipeline
// Given a GitLab pipeline cancelled after its propose job ran,
// When the weekly sample runs,
// Then that propose job's tokens are counted: the propose job writes and keeps its
// own tally, and the weekly sample gathers it.
func TestJudgeJobKeepsItsOwnTally(t *testing.T) {
	re := gathered(t)
	for _, propose := range proposersOfTally(t) {
		block := strings.Join(jobBlock(t, propose), "\n")
		if !strings.Contains(block, "*tally") && !strings.Contains(block, "sample --tally") {
			t.Errorf("%s writes no tally of its own: a pipeline cancelled before its apply job loses what it spent", propose)
		}
		if !strings.Contains(block, "workline-tally.jsonl") {
			t.Errorf("%s does not keep workline-tally.jsonl as an artifact", propose)
		}
		if !re.MatchString(propose) {
			t.Errorf("the weekly sample does not gather the tally of %s (pattern %s)", propose, re)
		}
	}
}

// GitLab sample read fails
// Given `sample:read` fails after calling the agent,
// When the next week's sample runs,
// Then that failed read's tokens are counted: the tally of
// workline:sample:read is gathered from that job, not only from the job
// after it, which a failed read never starts.
func TestSampleReadTallyGatheredFromItsOwnJob(t *testing.T) {
	if re := gathered(t); !re.MatchString("workline:sample:read") {
		t.Errorf("the weekly sample does not gather the tally of workline:sample:read (pattern %s)", re)
	}
}

// Sunday's late job, on GitLab
// Given jobs of the week 2026-W48 listed as GitLab lists them, their
// created_at with milliseconds, and a job created Sunday 23:50 UTC whose
// run ends Monday 00:15,
// When the Monday sample gathers the tallies,
// Then it downloads the week's jobs, the one made on its Monday at
// 00:00:00.000 included, and those up to the next Monday's 02:00 UTC,
// none from then on nor from before the week.
func TestSampleGathersTheWeeksJobsAtItsEdges(t *testing.T) {
	for _, tool := range []string{"jq", "date"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	realDate, _ := exec.LookPath("date")
	dir := t.TempDir()
	bin, runs := filepath.Join(dir, "bin"), filepath.Join(dir, "runs")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	jobs := `[
{"id":1,"name":"workline:propose","created_at":"2026-11-30T02:00:00.000Z"},
{"id":2,"name":"workline:apply","created_at":"2026-11-30T01:59:59.999Z"},
{"id":3,"name":"workline:propose","created_at":"2026-11-29T23:50:00.412Z"},
{"id":4,"name":"workline:warn:apply","created_at":"2026-11-23T00:00:00.000Z"},
{"id":5,"name":"workline:apply","created_at":"2026-11-22T23:59:59.999Z"}
]`
	list, downloads := filepath.Join(dir, "jobs.json"), filepath.Join(dir, "downloads")
	if err := os.WriteFile(list, []byte(jobs), 0o644); err != nil {
		t.Fatal(err)
	}
	stubs := map[string]string{
		"curl": `#!/bin/sh
url=
for a in "$@"; do case "$a" in http*) url=$a ;; esac; done
case "$url" in
  */artifacts/workline-tally.jsonl) id=${url%/artifacts/*}; id=${id##*/}; echo "$id" >> "$DOWNLOADS"; echo '{}' ;;
  *jobs\?*) page=${url##*page=}; if [ "$page" = 1 ]; then cat "$LIST"; else echo '[]'; fi ;;
esac
`,
		"date": `#!/bin/bash
expr=; have=0; rest=()
while [ $# -gt 0 ]; do
  case "$1" in
    -d) have=1; expr=$2; shift 2 ;;
    *) rest+=("$1"); shift ;;
  esac
done
if [ $have = 0 ]; then expr=$NOW
elif [[ ! $expr =~ [0-9]{4}-[0-9]{2}-[0-9]{2} ]]; then expr="$NOW $expr"; fi
exec "$REAL_DATE" "${rest[@]}" -d "$expr"
`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", "-c", talliesAnchorScript(t))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"),
		"LIST="+list, "DOWNLOADS="+downloads, "NOW=2026-11-30 08:07:00 UTC", "REAL_DATE="+realDate,
		"TZ=UTC", "WORKLINE_SAMPLE_WEEK=", "WORKLINE_RUNS_DIR="+runs,
		"WORKLINE_GITLAB_TOKEN=bot", "CI_API_V4_URL=https://gitlab.example/api/v4", "CI_PROJECT_ID=42")
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the anchor failed: %v\n%s", err, said)
	}
	got, _ := os.ReadFile(downloads)
	ids := strings.Fields(string(got))
	sort.Strings(ids)
	if want := []string{"2", "3", "4"}; fmt.Sprint(ids) != fmt.Sprint(want) {
		t.Errorf("the tallies downloaded are those of jobs %v, want %v", ids, want)
	}
}
