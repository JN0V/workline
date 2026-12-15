package reviewer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/jsonfile"
	"github.com/JN0V/workline/internal/base/verdict"
)

// readerAnswered is the review once the one reader answered a run that
// asked no lens (docs/adr/0078 §2): the review as post left it, the reader's
// note, the answer applied.
func readerAnswered(t *testing.T, note, why string) (Review, int) {
	t.Helper()
	runDir := t.TempDir()
	dir := filepath.Join(runDir, "out", "shadow")
	st := state{Head: "abc1234", Record: Record{Reviewed: []string{"old1234"}}}
	before := Review{Subject: "code", Status: verdict.Pass, Complete: true, Record: Record{Reviewed: []string{"old1234", "abc1234"}}, Verifier: &Verified{}}
	err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"ai-findings": "block"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), st),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
		writeJSON(filepath.Join(runDir, "out", "review.json"), before))
	if note != "" {
		err = errors.Join(err, os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte("- note: |\n    "+note+"\n"), 0o644))
	}
	if err != nil {
		t.Fatal(err)
	}
	code := verifiedApplied(runDir, t.TempDir(), why)
	var v Review
	if err := jsonfile.Read(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	return v, code
}

// Given a run that asked no lens, When the reader answers a BLOCK and a
// WARN, Then the review blocks on the first, an Important at its place
// kept in the record, and warns of the second, an Important that warns,
// owed an answer, not kept.
func TestReaderBlocksAndWarns(t *testing.T) {
	v, code := readerAnswered(t, "BLOCK a.go:3 — the scenario has no test\n    WARN b.go:7 — the doc names the old flag", "answered")
	at := func(where string) verdict.Finding {
		i := slices.IndexFunc(v.Findings, func(f verdict.Finding) bool { return f.Where == where })
		if i < 0 {
			t.Fatalf("no finding at %s: %+v", where, v.Findings)
		}
		return v.Findings[i]
	}
	if b := at("a.go:3"); b.Level != "" || b.Message != "Important: the scenario has no test" || b.Rule != verifierLens {
		t.Errorf("the block = %+v", b)
	}
	if w := at("b.go:7"); w.Level != "warn" || w.Message != "Important: the doc names the old flag" {
		t.Errorf("the warning = %+v", w)
	}
	if code != exitBlock || v.Status != verdict.Block || len(v.Record.Blocks) != 1 || v.Record.Blocks[0].Where != "a.go:3" {
		t.Errorf("exit %d, status %s, blocks %+v: want a block, one kept in the record", code, v.Status, v.Record.Blocks)
	}
	if !strings.Contains(v.Summary, "the reader: 1 blocking, 1 warning") || strings.Contains(v.Summary, "1 warnings") {
		t.Errorf("summary %q lacks the reader's line, its one warning in the singular", v.Summary)
	}
}

// Given a run that asked no lens, When the reader only warns, Then the
// review passes, its warning shown.
func TestReaderWarningAlonePasses(t *testing.T) {
	v, code := readerAnswered(t, "WARN b.go:7 — the doc names the old flag\n    no blocking defect", "answered")
	if code != 0 || v.Status != verdict.Pass || len(v.Findings) != 1 || v.Findings[0].Level != "warn" || len(v.Record.Blocks) != 0 {
		t.Errorf("exit %d, review %+v: want a pass with one warning", code, v)
	}
}

// Given a run that asked no lens, When the reader gives no answer, Then
// the change is not reviewed: the run ends as one whose agent was out of
// reach, and its commits are not recorded as read.
func TestReaderNoAnswerIsNoReview(t *testing.T) {
	v, code := readerAnswered(t, "", "the call timed out after 20m0s")
	if code != exitExternal || v.Status != verdict.BlockedExternal || v.Complete {
		t.Errorf("exit %d, status %s, complete %v: want the agent out of reach, the review not whole", code, v.Status, v.Complete)
	}
	if !slices.Equal(v.Record.Reviewed, []string{"old1234"}) {
		t.Errorf("recorded %v: the head must not be recorded as read", v.Record.Reviewed)
	}
	if !strings.Contains(v.Summary, "the reader gave no answer: the call timed out after 20m0s: the change is not reviewed") {
		t.Errorf("summary %q", v.Summary)
	}
}
