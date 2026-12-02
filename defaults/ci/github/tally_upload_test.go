package github

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JN0V/workline/internal/engine"
)

// tallyStep is a step of a workflow that writes or uploads the job's
// tally: the step that runs `workline sample --tally`, or the upload
// of the artifact workline-tally-….
type tallyStep struct {
	where     string // file and job
	cond      string
	upload    bool
	name      string // the artifact's name, for an upload
	overwrite bool
}

// tallySteps reads every workflow template the project ships
// (defaults/ci/github/*.yml). It never reads the project's own workflows
// (.github/workflows/*.yml): those are not the developer's to change.
func tallySteps(t *testing.T) []tallyStep {
	t.Helper()
	files, _ := filepath.Glob("*.yml")
	var out []tallyStep
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct {
					If   string         `yaml:"if"`
					Uses string         `yaml:"uses"`
					Run  string         `yaml:"run"`
					With map[string]any `yaml:"with"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for job, j := range w.Jobs {
			for _, s := range j.Steps {
				name := fmt.Sprint(s.With["name"])
				switch {
				case strings.Contains(s.Uses, "upload-artifact") && strings.Contains(name, "workline-tally"):
					out = append(out, tallyStep{where: file + " " + job, cond: s.If, upload: true, name: name, overwrite: s.With["overwrite"] == true})
				case strings.Contains(s.Run, "sample --tally"):
					out = append(out, tallyStep{where: file + " " + job, cond: s.If})
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no step writing or uploading a tally found")
	}
	return out
}

// Cancelled run kept
// Given a reviewer run cancelled by a newer push after its agent answered,
// When the weekly sample runs,
// Then that run's tokens are counted: the steps that write and upload the
// job's tally run in a cancelled run too. It reads the templates the
// project ships (defaults/ci/github/*.yml) only.
func TestTallyStepsRunInACancelledRun(t *testing.T) {
	for _, s := range tallySteps(t) {
		rest := strings.ReplaceAll(s.cond, "!cancelled()", "")
		if !strings.Contains(rest, "always()") && !strings.Contains(rest, "cancelled()") {
			t.Errorf("%s: the tally step runs `if: %s`, which never runs in a cancelled run", s.where, s.cond)
		}
	}
}

// Re-run kept
// Given a job re-run in the same workflow run,
// When the weekly sample runs,
// Then both attempts' tokens are counted: each attempt uploads its own
// artifact, none overwrites another's. It reads the templates the
// project ships (defaults/ci/github/*.yml) only.
func TestTallyArtifactsKeepEveryAttempt(t *testing.T) {
	uploads := 0
	for _, s := range tallySteps(t) {
		if !s.upload {
			continue
		}
		uploads++
		if s.overwrite {
			t.Errorf("%s: the tally artifact %q overwrites the one an earlier attempt uploaded", s.where, s.name)
		}
		if !strings.Contains(s.name, "run_attempt") {
			t.Errorf("%s: the tally artifact %q is named the same in every attempt of a run", s.where, s.name)
		}
	}
	if uploads == 0 {
		t.Error("no tally artifact upload found in the templates")
	}
}

// Sunday's late run
// Given a run started Sunday 23:50 UTC, the week's last, its tally
// uploaded when its job ends, Monday 00:15 UTC,
// When the Monday sample gathers the week 2026-W48,
// Then that tally is downloaded and its run counted in the week: the
// listing reaches 2 hours past the week's end, and no later.
func TestSampleGathersTheSundaysLateRun(t *testing.T) {
	arts := []sampleWeekArtifact{
		{1, "workline-tally-propose-1", "2026-11-23T00:00:00Z", false, false, "20261123T000000.000000000-propose", 100},
		{2, "workline-tally-review-1", "2026-11-30T00:15:00Z", false, false, "20261129T235000.000000000-reviewer", 200},
		{3, "workline-tally-warn-1", "2026-11-30T01:59:59Z", false, false, "20261130T013000.000000000-reviewer", 7},
		{4, "workline-tally-warn-1", "2026-11-30T02:00:00Z", false, false, "20261130T015500.000000000-reviewer", 7},
	}
	got, runs := gatherSampleWeekTallies(t, "", "2026-11-30 08:07:00 UTC", arts)
	if want := []string{"1", "2", "3"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the tallies downloaded are artifacts %v, want %v", got, want)
	}
	rows, err := engine.Tallies(runs)
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	fresh := 0
	for _, r := range rows {
		if at := r.Started(); !at.Before(from) && at.Before(to) {
			fresh += r.Fresh
		}
	}
	if fresh != 300 {
		t.Errorf("the week's fresh tokens: %d, want 300, the Sunday's late run's counted", fresh)
	}
}
