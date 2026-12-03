package tester

import (
	"strings"
	"testing"
)

// Refusal says where
// Given a test run that wrote no report on the base without the new
// tests (a module with no test there, its command exiting 1),
// When the red-first check refuses,
// Then the message says "on the base, without the new tests".
func TestRedFirstNoReportOnTheBaseSaysWithoutTheNewTests(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	repo := noSourceRepo(t, true)
	s, err := SettingsFrom(map[string]any{"test-command": gradleLike("1"), "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	p := prove(repo, "main", s)
	if p.v.Summary != "the red-first check did not run" || len(p.v.Findings) == 0 || p.v.Findings[0].Rule != "report-missing" {
		t.Fatalf("got %s %q %+v, want refused, report-missing", p.v.Status, p.v.Summary, p.v.Findings)
	}
	if !strings.Contains(p.v.Findings[0].Message, "on the base, without the new tests") {
		t.Errorf("message %q, want it to say \"on the base, without the new tests\"", p.v.Findings[0].Message)
	}
}
