package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestCopiesIssues: every issue copies.yaml seeds is held by a replay
// case and by no held-out case, and every issue file reads, with its
// source; so a round is never prepared with a case that is not there,
// nor with one held out.
func TestCopiesIssues(t *testing.T) {
	var defs struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(copiesYAML, &defs); err != nil {
		t.Fatal(err)
	}
	replay, err := issuesOf(filepath.Join("..", "replay"))
	if err != nil {
		t.Fatal(err)
	}
	held, err := issuesOf(filepath.Join("..", "heldout"))
	if err != nil {
		t.Fatal(err)
	}
	if len(replay) == 0 || len(held) == 0 {
		t.Fatalf("%d replay issues, %d held out: the cases are not read", len(replay), len(held))
	}
	for _, c := range defs.Copies {
		if n := len(c.Issues) + len(c.IssueFiles); n != 3 {
			t.Errorf("%s seeds %d issues; Round L asks 3 a copy", c.Name, n)
		}
		for _, id := range c.Issues {
			key := fmt.Sprintf("%s#%d", c.Repo, id)
			if len(replay[key]) == 0 {
				t.Errorf("%s: no replay case holds %s", c.Name, key)
			}
			if len(held[key]) > 0 {
				t.Errorf("%s: %s is held out (%s)", c.Name, key, held[key][0].Case)
			}
		}
		for _, f := range c.IssueFiles {
			if _, err := issueFile(f); err != nil {
				t.Errorf("%s: %v", c.Name, err)
			}
		}
	}
}

// TestKotlinNeedsCompiler: Given the kotlin copy on a machine with no
// Java compiler, When prepare reads its needs, Then javac is missing on
// this machine.
func TestKotlinNeedsCompiler(t *testing.T) {
	var defs struct {
		Copies []copyDef `yaml:"copies"`
	}
	if err := yaml.Unmarshal(copiesYAML, &defs); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(defs.Copies, func(c copyDef) bool { return c.Name == "kotlin" })
	if i < 0 {
		t.Fatal("copies.yaml holds no kotlin copy")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANDROID_HOME", t.TempDir())
	if got := missing(defs.Copies[i].Needs); !slices.Contains(got, "javac") {
		t.Errorf("missing on a machine with no Java compiler: %v, want javac", got)
	}
}
