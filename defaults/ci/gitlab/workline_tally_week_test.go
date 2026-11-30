package gitlab

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// talliesAnchorScript is the shell the `.workline:tallies` anchor runs,
// its YAML items read as the runner would run them.
func talliesAnchorScript(t *testing.T) string {
	t.Helper()
	block := jobBlock(t, ".workline:tallies")
	var items [][]string
	for _, l := range block[1:] {
		switch {
		case strings.HasPrefix(l, "  - "):
			items = append(items, []string{strings.TrimPrefix(l, "  - ")})
		case strings.HasPrefix(l, "    ") && len(items) > 0:
			items[len(items)-1] = append(items[len(items)-1], strings.TrimPrefix(l, "    "))
		}
	}
	var out []string
	for _, it := range items {
		head, rest := it[0], it[1:]
		switch {
		case head == "|" || head == ">":
			out = append(out, strings.Join(rest, "\n"))
		case strings.HasPrefix(head, "'"):
			out = append(out, strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(head, "'"), "'"), "''", "'"))
		default:
			out = append(out, head)
		}
	}
	return strings.Join(out, "\n")
}

// Only the week
// Given jobs of the last 15 days, the week 2026-W48 asked for (jobs the
// Sunday before it, the week before it and the Monday after it listed),
// When the Monday sample gathers the tallies of the jobs,
// Then it downloads only the tallies of the jobs created from that
// week's Monday 00:00 UTC to the next Monday's 00:00: jobs 101, 102 and
// 103, whose names the jq pattern matches, none of the others.
// It runs the `.workline:tallies` anchor with a curl that lists the
// jobs.
func TestSampleGathersOnlyTheSampledWeeksJobs(t *testing.T) {
	for _, tool := range []string{"jq", "date"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	realDate, _ := exec.LookPath("date")
	dir := t.TempDir()
	bin, runs, zips := filepath.Join(dir, "bin"), filepath.Join(dir, "runs"), filepath.Join(dir, "zips")
	for _, d := range []string{bin, zips} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// newest first, as GitLab lists them
	jobs := `[
{"id":90,"name":"workline:propose","created_at":"2026-11-30T05:50:00Z"},
{"id":101,"name":"workline:propose","created_at":"2026-11-29T10:00:00Z"},
{"id":105,"name":"workline:gates","created_at":"2026-11-26T10:00:00Z"},
{"id":102,"name":"workline:apply","created_at":"2026-11-25T09:00:00Z"},
{"id":103,"name":"workline:warn:apply","created_at":"2026-11-23T00:00:00Z"},
{"id":91,"name":"workline:apply","created_at":"2026-11-22T23:59:59Z"},
{"id":92,"name":"workline:propose","created_at":"2026-11-16T10:00:00Z"}
]`
	list, downloads := filepath.Join(dir, "jobs.json"), filepath.Join(dir, "downloads")
	if err := os.WriteFile(list, []byte(jobs), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"90", "91", "92", "101", "102", "103", "105"} {
		row := fmt.Sprintf("{\"run\":\"20261125T000000.000000000-job%s\",\"calls\":1,\"fresh\":1}\n", id)
		if err := os.WriteFile(filepath.Join(zips, id), []byte(row), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stubs := map[string]string{
		"curl": `#!/bin/sh
url=
for a in "$@"; do case "$a" in http*) url=$a ;; esac; done
case "$url" in
  */artifacts/workline-tally.jsonl) id=${url%/artifacts/*}; id=${id##*/}; echo "$id" >> "$DOWNLOADS"; cat "$ZIPS/$id" ;;
  *jobs\?*) page=${url##*page=}; if [ "$page" = 1 ]; then cat "$LIST"; else echo '[]'; fi ;;
esac
`,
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
	cmd := exec.Command("sh", "-c", talliesAnchorScript(t))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"),
		"LIST="+list, "ZIPS="+zips, "DOWNLOADS="+downloads, "NOW=2026-11-30 08:07:00 UTC", "REAL_DATE="+realDate,
		"TZ=UTC", "WORKLINE_SAMPLE_WEEK=2026-W48", "WORKLINE_RUNS_DIR="+runs,
		"WORKLINE_GITLAB_TOKEN=bot", "CI_API_V4_URL=https://gitlab.example/api/v4", "CI_PROJECT_ID=42")
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the anchor failed: %v\n%s", err, said)
	}
	got, _ := os.ReadFile(downloads)
	ids := strings.Fields(string(got))
	sort.Strings(ids)
	if want := []string{"101", "102", "103"}; fmt.Sprint(ids) != fmt.Sprint(want) {
		t.Errorf("the tallies downloaded are those of jobs %v, want only the week's %v", ids, want)
	}
}

// Kept 8 days
// Given a job that calls an agent, on GitLab,
// When it keeps its tally as an artifact,
// Then the tally expires after 8 days: no job keeping
// workline-tally.jsonl expires it after 2 weeks, and the propose, apply
// and warn-apply jobs expire it after 8 days. A job that keeps it for a
// day only (the sample's read) is left as it is, and so is the curator's
// propose job, which keeps the tally in one artifact with the curator's
// history, read back next week and kept 90 days on purpose.
func TestGitLabTalliesExpireAfterEightDays(t *testing.T) {
	data, err := os.ReadFile("workline.gitlab-ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	type kept struct {
		tally  bool
		expire string
	}
	jobs := map[string]*kept{}
	var order []string
	var cur *kept
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.ContainsAny(line[:1], " \t#") && strings.Contains(line, ":") {
			name, _, _ := strings.Cut(line, ": ")
			cur = &kept{}
			jobs[name] = cur
			order = append(order, name)
			continue
		}
		if cur == nil {
			continue
		}
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "paths:") && strings.Contains(trim, "workline-tally.jsonl"):
			cur.tally = true
		case strings.HasPrefix(trim, "expire_in:"):
			v, _, _ := strings.Cut(strings.TrimPrefix(trim, "expire_in:"), " #")
			cur.expire = strings.TrimSpace(v)
		}
	}
	eight := 0
	for _, name := range order {
		k := jobs[name]
		if !k.tally {
			continue
		}
		switch {
		case k.expire == "8 days":
			eight++
		case k.expire == "1 day":
		case k.expire == "90 days" && strings.Contains(name, "curator"):
		default:
			t.Errorf("%s keeps its tally with expire_in %q, want 8 days", name, k.expire)
		}
	}
	if eight < 3 {
		t.Errorf("%d jobs keep their tally 8 days, want at least the propose, apply and warn-apply jobs", eight)
	}
}
