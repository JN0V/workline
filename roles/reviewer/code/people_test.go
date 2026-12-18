package reviewer

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The verifier reads what the people of the project said in comments on
// the issue the change closes and on its merge request (#2400): an
// owner's later ask, or a waiver. Workline's own comments, a bot's and an
// outsider's are left out; comments the forge refuses are said.
func TestPeopleSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(path, []byte(`{"issues": [{"id": 4, "title": "x", "labels": [], "comments": [
		{"body": "The real run on the trial copy is waived for this one.", "author": "owner", "insider": true, "created": "2026-11-20"},
		{"body": "a bot's word", "author": "ci", "bot": true},
		{"body": "an outsider's word", "author": "someone"},
		{"body": "the developer's state\n\n<!-- workline:developer -->", "author": "workline-bot", "insider": true}]},
		{"id": 5, "title": "y", "labels": [], "comments": []}],
		"merge-requests": [{"id": 7, "branch": "change", "title": "z", "labels": [], "comments": [
		{"body": "One more thing:\nsay it in the docs.", "author": "maintainer", "insider": true}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_FORGE", "fake:"+path)
	t.Setenv("WORKLINE_TARGET", "merge-request:7")
	got, _ := peopleSaid(t.TempDir(), []ClosedIssue{{ID: 4}, {ID: 5}}, 160)
	for _, want := range []string{peopleHead, "### On the issue #4", "owner, 2026-11-20 (the latest):", "> The real run on the trial copy is waived for this one.",
		"### On the merge request", "maintainer (the latest):", "> One more thing:\n> say it in the docs."} {
		if !strings.Contains(got, want) {
			t.Errorf("peopleSaid lacks %q:\n%s", want, got)
		}
	}
	for _, lacks := range []string{"a bot's word", "an outsider's word", "the developer's state", "#5"} {
		if strings.Contains(got, lacks) {
			t.Errorf("peopleSaid holds %q:\n%s", lacks, got)
		}
	}
	if cut, n := peopleSaid(t.TempDir(), []ClosedIssue{{ID: 4}}, 5); !strings.Contains(cut, "past issue-lines-max") || n <= 5 {
		t.Errorf("past its limit, not cut:\n%s", cut)
	}

	if err := os.WriteFile(path, []byte(`{"issues": [{"id": 4, "title": "x", "labels": [], "comments": []}],
		"merge-requests": [{"id": 7, "branch": "change", "title": "z", "labels": [], "comments": []}], "notes-refused": [7]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := peopleSaid(t.TempDir(), []ClosedIssue{{ID: 4}}, 160); !strings.Contains(got, "### On the merge request\n\nIts comments could not be read") {
		t.Errorf("a refused read is not said:\n%s", got)
	}

	t.Setenv("WORKLINE_TARGET", "")
	if got, _ := peopleSaid(t.TempDir(), []ClosedIssue{{ID: 4}}, 160); got != "" {
		t.Errorf("no comment of a person: %q, want none", got)
	}
	t.Setenv("WORKLINE_FORGE", "")
	if got, _ := peopleSaid(t.TempDir(), []ClosedIssue{{ID: 4}}, 160); got != "" {
		t.Errorf("no forge: %q, want none", got)
	}
}

// The verifier's task quotes what the people of the project said, beside
// the issue (#2400).
func TestVerifierTaskQuotesPeople(t *testing.T) {
	repo := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // the user's hooks stay out
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-qm", "start")
	base := run("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n\nvar X = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("commit", "-qam", "x")
	head := run("rev-parse", "HEAD")

	runDir := t.TempDir()
	people := peopleHead + "\n### On the issue #4\n\nowner:\n\n> The real run is waived.\n"
	if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Base: base, From: base, Head: head, People: people}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{})); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_AI", "none")
	v := Review{Status: "pass"}
	if err := askVerifier(runDir, repo, &v); err != nil {
		t.Fatalf("verifier: %v", err)
	}
	task, err := os.ReadFile(filepath.Join(runDir, "out", "shadow", "in", "task.md"))
	if err != nil {
		t.Fatalf("no task: %v (review %+v)", err, v)
	}
	if !strings.Contains(string(task), people) {
		t.Errorf("the task does not quote the people's comments:\n%s", task)
	}
}
