package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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

// TestDoctorSays: Given a copy whose test command does not run on HEAD,
// or is not set, When prepare reads its doctor, Then its line says so,
// naming doctor.txt, not "ok"; Given one whose doctor warns only on a
// lint tool it lacks, Then it stays "ok"; Given a doctor that blocks or
// whose report is unread, Then that is said, the test command's too.
func TestDoctorSays(t *testing.T) {
	report := func(checks string) []byte {
		return []byte(`{"status": "pass", "summary": "2 warnings: some checks do not run", "checks": [` +
			`{"area": "machine", "rule": "tool-missing", "where": "ktlint", "level": "warn", "message": "ktlint is not on your PATH"},` + checks + `]}`)
	}
	exit1 := &exec.ExitError{}
	for _, tc := range []struct {
		name   string
		report []byte
		err    error
		want   string // "ok", or what the line holds
	}{
		{"test command does not run", report(`{"area": "repository", "rule": "test-command-fails", "where": "tester", "level": "warn",
			"message": "the test command ` + "`./gradlew --console=plain testDebugUnitTest`" + ` does not run on HEAD: … [JAVA_COMPILER]"}`), nil, "test-command-fails"},
		{"test command not set", report(`{"area": "repository", "rule": "test-command-missing", "where": "tester", "level": "warn", "message": "no test-command is set"}`), nil, "test-command-missing"},
		{"lint tool only", report(`{"area": "repository", "rule": "test-command-runs", "where": "tester", "level": "ok", "message": "the test command runs on HEAD"}`), nil, "ok"},
		{"blocks", []byte(`{"status": "block", "summary": "1 problem, 0 warnings", "checks": []}`), exit1, "1 problem, 0 warnings"},
		{"blocks, test command does not run", []byte(`{"status": "block", "summary": "1 problem, 1 warning", "checks": [` +
			`{"area": "repository", "rule": "test-command-fails", "where": "tester", "level": "warn", "message": "does not run on HEAD"}]}`), exit1, "test-command-fails"},
		{"unread", nil, errors.New("exit status 2"), "exit status 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := doctorSays(tc.report, tc.err)
			if tc.want == "ok" {
				if got != "ok" {
					t.Errorf("doctor: %s, want ok", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "doctor.txt") {
				t.Errorf("doctor: %s, want it naming %s and doctor.txt", got, tc.want)
			}
		})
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
