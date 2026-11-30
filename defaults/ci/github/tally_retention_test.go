package github

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Kept 8 days
// Given a job that calls an agent,
// When it uploads its tally,
// Then the tally expires after 8 days: every tally upload of the
// templates the project ships (defaults/ci/github/*.yml) has
// `retention-days: 8`.
func TestTallyUploadsKeepEightDays(t *testing.T) {
	files, _ := filepath.Glob("*.yml")
	uploads := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct {
					Uses string         `yaml:"uses"`
					With map[string]any `yaml:"with"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for job, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.Contains(s.Uses, "upload-artifact") || !strings.Contains(fmt.Sprint(s.With["name"]), "workline-tally") {
					continue
				}
				uploads++
				if got := fmt.Sprint(s.With["retention-days"]); got != "8" {
					t.Errorf("%s %s: the tally is kept retention-days %s, want 8", file, job, got)
				}
			}
		}
	}
	if uploads == 0 {
		t.Error("no tally artifact upload found in the templates")
	}
}
