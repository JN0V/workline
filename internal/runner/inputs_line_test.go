package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/runner/role"
)

// The titles of the two issues the wake and the weekly sample keep on the
// forge: where their output is read from.
const (
	wakeIssueTitle   = "workline: where the line may be drifting"
	sampleIssueTitle = "workline: the weekly sample of every role's acts"
)

// lineInputsEnv is the environment of a run with no target, on a
// simulated forge holding state, git run apart from the machine's
// config. It returns the env and the forge's file.
func lineInputsEnv(t *testing.T, state forge.FakeState) ([]string, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	repo, _, _ := gitRepo(t)
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{"WORKLINE_REPO=" + repo, "WORKLINE_FORGE=fake:" + path}, path
}

// bugIssue is an open issue labelled bug, with this number and title.
func bugIssue(id int, title string) forge.FakeItem {
	return forge.FakeItem{ID: id, Title: title, Labels: []string{"bug"}, Comments: []forge.FakeComment{}}
}

// Issues by label
// Given a role declaring `issues`,
// When it runs,
// Then its task holds the open issues, of any label (#2633), every page
// read, the cut said.
func TestInputsIssuesByLabel(t *testing.T) {
	read := func(state forge.FakeState) (string, []string) {
		t.Helper()
		env, _ := lineInputsEnv(t, state)
		out, cuts, err := readInputs(&role.Role{Inputs: []string{"issues"}}, env)
		if err != nil {
			t.Fatalf("readInputs: %v", err)
		}
		return out, cutLines(cuts)
	}

	// The open issues only, of any label, one line each with number,
	// title, labels.
	crash := bugIssue(17, "Crash on save")
	crash.Labels = []string{"bug", "regression"}
	closed := bugIssue(3, "Already fixed crash")
	closed.Closed = true
	out, cuts := read(forge.FakeState{Issues: []forge.FakeItem{
		crash,
		{ID: 2, Title: "Typo in the readme", Labels: []string{"docs"}, Comments: []forge.FakeComment{}},
		closed,
		{ID: 4, Title: "Unlabelled thing", Labels: []string{}, Comments: []forge.FakeComment{}},
	}})
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Crash on save") {
			line = l
		}
	}
	if line == "" {
		t.Fatalf("the task lacks the open bug issue: %q", out)
	}
	for _, want := range []string{"17", "bug", "regression"} {
		if !strings.Contains(line, want) {
			t.Errorf("the issue's line lacks %q: %q", want, line)
		}
	}
	for _, want := range []string{"#2 Typo in the readme [docs]", "#4 Unlabelled thing"} {
		if !strings.Contains(out, want) {
			t.Errorf("the task lacks %q, an open issue not labelled bug: %q", want, out)
		}
	}
	if strings.Contains(out, "Already fixed crash") {
		t.Errorf("the task holds a closed issue: %q", out)
	}
	if len(cuts) != 0 {
		t.Errorf("a cut said where nothing was cut: %v", cuts)
	}

	// Past its 3000 bytes the text is cut on a line, and the cut says the
	// input's name, its size before and after.
	var many []forge.FakeItem
	for i := 1; i <= 50; i++ {
		many = append(many, bugIssue(i, fmt.Sprintf("capissue %02d %s", i, strings.Repeat("x", 60))))
	}
	out, cuts = read(forge.FakeState{Issues: many})
	m := regexp.MustCompile(`issues cut from (\d+) to (\d+) bytes`).FindStringSubmatch(strings.Join(cuts, "\n"))
	if m == nil {
		t.Fatalf("the cut is not said as `issues cut from N to M bytes`: %v", cuts)
	}
	if !strings.Contains(strings.Join(cuts, "\n"), "left out: the oldest open issues, on the forge's list of open issues") {
		t.Errorf("the cut does not say where the rest is: %v", cuts)
	}
	before, _ := strconv.Atoi(m[1])
	after, _ := strconv.Atoi(m[2])
	if after > 3000 || after <= 2900 || before <= 3000 {
		t.Errorf("cut from %d to %d bytes: want the text cut to just under 3000", before, after)
	}
	if !strings.Contains(out, "\n\n[cut]\n") {
		t.Errorf("the task does not end its issues on a whole line, then [cut]: %q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "capissue") && !strings.Contains(l, strings.Repeat("x", 60)) {
			t.Errorf("a line of the task is cut through: %q", l)
		}
	}
	// The cut leaves out the oldest: the newest issue, the one a role
	// most needs before it opens another, is kept, the oldest dropped.
	if !strings.Contains(out, "#50 capissue 50") {
		t.Errorf("the cut drops the newest issue #50: %q", out)
	}
	if strings.Contains(out, "#1 capissue 01") {
		t.Errorf("the cut keeps the oldest issue #1 over newer ones: %q", out)
	}

	// Every page: more open bugs than a page, all within the cap, are
	// all read.
	many = nil
	for i := 1; i <= 150; i++ {
		many = append(many, bugIssue(i, "pgx"))
	}
	out, cuts = read(forge.FakeState{Issues: many})
	if n := strings.Count(out, "pgx"); n != 150 || len(cuts) != 0 {
		t.Errorf("the task holds %d of 150 open bug issues, cuts %v: want them all, none cut", n, cuts)
	}
}

// The wake
// Given a role declaring `wake`,
// When it runs,
// Then its task holds the wake script's latest output.
func TestInputsWakeLatestOutput(t *testing.T) {
	env, path := lineInputsEnv(t, forge.FakeState{Issues: []forge.FakeItem{
		{ID: 1, Title: wakeIssueTitle, Body: "closed wake output", Closed: true, Labels: []string{}, Comments: []forge.FakeComment{}},
	}})
	f := &forge.Fake{Path: path}
	if _, err := f.KeepIssue(wakeIssueTitle, "older wake output", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.KeepIssue(wakeIssueTitle, "latest wake output", true); err != nil {
		t.Fatal(err)
	}
	out, _, err := readInputs(&role.Role{Inputs: []string{"wake"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	if !strings.Contains(out, "latest wake output") {
		t.Errorf("the task lacks the wake's latest output: %q", out)
	}
	for _, not := range []string{"older wake output", "closed wake output"} {
		if strings.Contains(out, not) {
			t.Errorf("the task holds %q, not the wake's latest output: %q", not, out)
		}
	}
}

// The sample
// Given a role declaring `sample`,
// When it runs,
// Then its task holds the last weekly sample's results.
func TestInputsSampleLastResults(t *testing.T) {
	env, path := lineInputsEnv(t, forge.FakeState{})
	f := &forge.Fake{Path: path}
	id, err := f.KeepIssue(sampleIssueTitle, "the weekly sample", true)
	if err != nil {
		t.Fatal(err)
	}
	issue := forge.Target{Kind: "issue", ID: id}
	for week, text := range map[string]string{
		"2026-W46": "results of week forty-six: two docs false",
		"2026-W47": "results of week forty-seven: none false",
	} {
		_ = week
		_ = text
	}
	if err := f.Sticky(issue, "results of week forty-six: two docs false", forge.Marker("sample:2026-W46"), true); err != nil {
		t.Fatal(err)
	}
	if err := f.Sticky(issue, "results of week forty-seven: none false", forge.Marker("sample:2026-W47"), true); err != nil {
		t.Fatal(err)
	}
	out, _, err := readInputs(&role.Role{Inputs: []string{"sample"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	if !strings.Contains(out, "results of week forty-seven: none false") {
		t.Errorf("the task lacks the last weekly sample's results: %q", out)
	}
	if strings.Contains(out, "week forty-six") {
		t.Errorf("the task holds an earlier week's results: %q", out)
	}
}

// The runs
// Given a role declaring `runs`,
// When it runs,
// Then its task holds the run records of the last 7 days (a fixed window, not declared).
func TestInputsRunsOfTheLastSevenDays(t *testing.T) {
	now := clock.Now()
	at := func(back time.Duration) string { return now.Add(-back).UTC().Format(time.RFC3339) }
	day := 24 * time.Hour
	env, _ := lineInputsEnv(t, forge.FakeState{Runs: []forge.Run{
		{Name: "inwindow-ci-run", Workflow: "ci.yml", Status: "completed", Success: true, Started: at(day), Updated: at(day)},
		{Name: "inwindow-release-run", Workflow: "release.yml", Status: "completed", Success: false, Started: at(6*day + 12*time.Hour), Updated: at(6*day + 12*time.Hour)},
		{Name: "outside-ci-run", Workflow: "ci.yml", Status: "completed", Success: true, Started: at(7*day + 12*time.Hour), Updated: at(7*day + 12*time.Hour)},
		{Name: "outside-release-run", Workflow: "release.yml", Status: "completed", Success: true, Started: at(14 * day), Updated: at(14 * day)},
	}})
	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	for _, want := range []string{"inwindow-ci-run", "inwindow-release-run"} {
		if !strings.Contains(out, want) {
			t.Errorf("the task lacks the run %q of the last 7 days: %q", want, out)
		}
	}
	for _, not := range []string{"outside-ci-run", "outside-release-run"} {
		if strings.Contains(out, not) {
			t.Errorf("the task holds the run %q, older than 7 days: %q", not, out)
		}
	}
}

// Runs past the cap
// Given a week whose runs' start times pass the input's cap,
// When a role declaring `runs` runs,
// Then every kind of run is still counted, the rare run keeps its start
// time, and the cut of the most repeated ones' is said.
func TestInputsRunsPastTheCapKeepTheCountsAndTheRare(t *testing.T) {
	t.Setenv("WORKLINE_CLOCK", "2026-12-02T12:00:00Z")
	newest := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	runs := []forge.Run{{Name: "once by hand", Workflow: "tidy.yml", Event: "workflow_dispatch", Status: "completed", Conclusion: "success", Success: true, Started: "2026-11-26T18:08:40Z"}}
	for i := range 4000 {
		runs = append(runs, forge.Run{Name: "always red", Workflow: "ci.yml", Event: "schedule", Status: "completed", Conclusion: "failure", Started: newest.Add(-time.Duration(i) * 2 * time.Minute).Format(time.RFC3339)})
	}
	env, _ := lineInputsEnv(t, forge.FakeState{Runs: runs})
	out, cuts, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	for _, want := range []string{
		"4001 runs, started from 2026-11-26 18:08 to 2026-12-02 11:00 UTC",
		"- ci.yml on schedule: failure, 4000, from 2026-11-26 21:42 to 2026-12-02 11:00 UTC\n",
		`- tidy.yml on workflow_dispatch: success, "once by hand": 2026-11-26 18:08`,
		"[cut]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the task lacks %q: %q", want, out)
		}
	}
	if len(cuts) != 1 || !strings.Contains(cuts[0].String(), "runs cut from") || !strings.Contains(cuts[0].String(), "the start times of the runs repeated most") {
		t.Errorf("cuts = %v: want the runs' one, saying what was left out", cuts)
	}
}

// A green loop on the only item
// Given 40 green runs of one kind, all on the one item,
// When a role declaring `runs` runs,
// Then the count line names that item.
func TestInputsRunsGreenLoopOnTheOnlyItemIsNamed(t *testing.T) {
	t.Setenv("WORKLINE_CLOCK", "2026-12-02T12:00:00Z")
	newest := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	var runs []forge.Run
	for i := range 40 {
		runs = append(runs, forge.Run{Name: "develop #9", Workflow: "develop.yml", Event: "workflow_dispatch", Status: "completed", Conclusion: "success", Success: true, Started: newest.Add(-time.Duration(i) * 15 * time.Minute).Format(time.RFC3339)})
	}
	env, _ := lineInputsEnv(t, forge.FakeState{Runs: runs})
	out, _, err := readInputs(&role.Role{Inputs: []string{"runs"}}, env)
	if err != nil {
		t.Fatalf("readInputs: %v", err)
	}
	if want := "- develop.yml on workflow_dispatch: success, 40, from 2026-12-02 01:15 to 2026-12-02 11:00 UTC; all named \"develop #9\"\n"; !strings.Contains(out, want) {
		t.Errorf("the task lacks %q: %q", want, out)
	}
}

// Nothing there
// Given no wake output was ever written,
// When a role declaring `wake` runs,
// Then the run stops with the error `input wake not read`.
func TestInputsWakeNeverWrittenIsNotRead(t *testing.T) {
	closed := forge.FakeItem{ID: 5, Title: wakeIssueTitle, Body: "a wake output once", Closed: true, Labels: []string{}, Comments: []forge.FakeComment{}}
	other := forge.FakeItem{ID: 6, Title: "Something else", Body: "b", Labels: []string{"bug"}, Comments: []forge.FakeComment{}}
	for name, state := range map[string]forge.FakeState{
		"no issue at all":             {},
		"other open issues only":      {Issues: []forge.FakeItem{other}},
		"the wake's issue only closed": {Issues: []forge.FakeItem{other, closed}},
	} {
		env, _ := lineInputsEnv(t, state)
		out, _, err := readInputs(&role.Role{Inputs: []string{"wake"}}, env)
		if err == nil || !strings.HasPrefix(err.Error(), "input wake not read") {
			t.Errorf("%s: readInputs = %q, %v; want the error `input wake not read`", name, out, err)
		}
	}

	// The same run with the wake's issue written does not stop.
	env, path := lineInputsEnv(t, forge.FakeState{Issues: []forge.FakeItem{other}})
	if _, err := (&forge.Fake{Path: path}).KeepIssue(wakeIssueTitle, "a wake output", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readInputs(&role.Role{Inputs: []string{"wake"}}, env); err != nil {
		t.Errorf("with the wake's output written, readInputs = %v; want none", err)
	}
}
