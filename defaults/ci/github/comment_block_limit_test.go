package github

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// commentBlockMax is the reviewer's limit, read from its role file.
func commentBlockMax(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "roles", "reviewer", "role.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Settings struct {
			Max int `yaml:"comment-block-max"`
		} `yaml:"settings"`
	}
	if err := yaml.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if r.Settings.Max <= 0 {
		t.Fatal("comment-block-max not read from roles/reviewer/role.yaml")
	}
	return r.Settings.Max
}

// Limit held
// Given any file in defaults/ci/github/,
// When its longest comment block is counted (consecutive lines that are
// whole-line comments),
// Then it is at most comment-block-max lines.
func TestShippedGithubTemplatesHoldCommentBlockLimit(t *testing.T) {
	limit := commentBlockMax(t)
	files, err := filepath.Glob("*.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no template found in defaults/ci/github")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		run, longest, at := 0, 0, 0
		for i, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				run++
				if run > longest {
					longest, at = run, i+2-run
				}
				continue
			}
			run = 0
		}
		if longest > limit {
			t.Errorf("%s: a comment block of %d lines from line %d; the limit is %d", file, longest, at, limit)
		}
	}
}
