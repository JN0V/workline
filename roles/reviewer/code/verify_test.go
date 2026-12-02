package reviewer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/kit/verdict"
)

// A verifier that cannot be prepared (here the diff: no such commits)
// leaves the review as it was, and says it gave no answer (#2308).
func TestVerifierNotPreparedGivesNoAnswer(t *testing.T) {
	runDir := t.TempDir()
	if err := errors.Join(os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"verifier": "shadow"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{Base: "nope", From: "nope", Head: "nope"}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{})); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_AI", "fake:x")
	v := Review{Status: "block", Summary: "1 finding"}
	askVerifier(runDir, t.TempDir(), &v)
	if v.Status != "block" || !strings.HasPrefix(v.Summary, "1 finding; the verifier gave no answer: ") || v.Verifier == nil || v.Verifier.NoAnswer == "" {
		t.Errorf("review = %+v, want it as it was, and the verifier's no answer said", v)
	}
	if exists(filepath.Join(runDir, "out", "shadow", "in", "task.md")) {
		t.Error("a task was left for the engine to ask")
	}
}

// The verifier's answer, once asked: each point kept or dropped with its
// reason, what it added, one summary line; an answer out of its format,
// one saying it will not verify, or no note, is a refusal; a call that
// failed gives no answer (#2308). What it adds blocks (#2392); none, the
// review stands as it was.
func TestVerifierAnswerRecorded(t *testing.T) {
	cases := []struct{ why, answer, said, record, status string }{
		{"answered", "- note: |\n    KEEP C1 — divides by zero\n    DROP C2 — not this change's\n    DROP C9 — never shown\n    BLOCK a/b.go:3 — no test\n",
			"verifier (shadow): 1 kept, 2 dropped, 1 added", `"kept":["C1 — divides by zero"],"dropped":["C2 — not this change's","C9 — never shown"],"added":["a/b.go:3 — no test"]`, "block"},
		{"answered", "- note: no blocking defect\n", "verifier (shadow): 0 kept, 0 dropped, 0 added", `"shown":["C1`, "pass"},
		{"answered", "- note: \"**No blocking defect.**\"\n", "verifier (shadow): 0 kept, 0 dropped, 0 added", `"shown":["C1`, "pass"},
		{"answered", "- note: NO BLOCKING DEFECT\n", "verifier (shadow): 0 kept, 0 dropped, 0 added", `"shown":["C1`, "pass"},
		{"answered", "- note: I will not verify this change.\n", "the verifier gave no answer: refused, in none of its forms: I will not verify this change.", `"no-answer":"refused, in none of its forms: I will not verify this change."`, "pass"},
		{"answered", "- finding: {title: x}\n", "the verifier gave no answer: refused, in none of its forms: map[", `"shown":["C1`, "pass"},
		{"answered", "I will not answer this.\n", "the verifier gave no answer: refused, in none of its forms: ", `"no-answer":"refused, in none of its forms: `, "pass"},
		{"the agent did not answer within 10m0s", "", "the verifier gave no answer: the agent did not answer within 10m0s", `"no-answer":"the agent did not answer within 10m0s"`, "pass"},
	}
	for _, c := range cases {
		runDir := t.TempDir()
		dir := filepath.Join(runDir, "out", "shadow")
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"verifier": "shadow"}`), 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
			writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
			writeJSON(filepath.Join(runDir, "out", "review.json"), Review{Status: "pass", Summary: "0 findings", Verifier: &Verified{Shown: []string{"C1 correctness, at a.go:1: x", "C2 tests, at a.go:2: y"}}})); err != nil {
			t.Fatal(err)
		}
		if c.answer != "" {
			if err := os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte(c.answer), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want := 0
		if c.status == "block" {
			want = exitBlock
		}
		if code := verified(runDir, t.TempDir(), c.why); code != want {
			t.Fatalf("%q: exit %d, want %d", c.answer, code, want)
		}
		var v Review
		if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
			t.Fatal(err)
		}
		record, _ := json.Marshal(v.Verifier)
		if !strings.HasPrefix(v.Summary, "0 findings; ") || !strings.Contains(v.Summary, "; "+c.said) || !strings.Contains(string(record), c.record) || v.Status != c.status {
			t.Errorf("%q: recorded %s, review %+v", c.answer, record, v)
		}
	}
}

// A finding the verifier drops warns, its reason beside it, out of the
// record's blocks; one it keeps is left as it was; a point it adds
// blocks, an Important at its place, with its reason (#2392).
func TestVerifierApplied(t *testing.T) {
	f := Finding{Lens: "correctness", Severity: "important", Title: "divides by zero", Why: "one value", Where: "a.go:3", Verified: "verified, independence: model"}
	g := Finding{Lens: "tests", Severity: "important", Title: "no test", Why: "none", Where: "a.go:9", Verified: "verified, independence: model"}
	for _, c := range []struct{ answer, status, level, says string }{
		{"DROP C1 — the issue asks it", "block", "warn", "dropped by the verifier, a warning only: the issue asks it"},
		{"KEEP C1 — it does", "block", "", ""},
		{"DROP C1 — asked\n    DROP C2 — not this change's", "pass", "warn", "dropped by the verifier"},
		{"DROP C1 — asked\n    DROP C2 — no\n    BLOCK b.go:1 — b breaks", "block", "warn", "dropped by the verifier"},
	} {
		runDir := t.TempDir()
		dir := filepath.Join(runDir, "out", "shadow")
		v := Review{Change: []Finding{f, g}, Record: Record{Blocks: []Block{{Lens: f.Lens, Where: f.Where}, {Lens: g.Lens, Where: g.Where}}}, Verifier: &Verified{}}
		for _, x := range v.Change {
			v.Findings = append(v.Findings, verdict.Finding{Rule: x.Lens, Where: x.Where, Message: message(x)})
		}
		v.Status, v.Summary = status(v.Findings), "2 findings on the change; the author fixes what blocks"
		data, _ := json.Marshal(map[string]any{"verifier": "shadow", "ai-findings": "block"})
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
			os.WriteFile(filepath.Join(runDir, "in", "settings.json"), data, 0o644),
			writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
			writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{Related: []Finding{f, g}}),
			writeJSON(filepath.Join(runDir, "out", "review.json"), v),
			os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), []byte("- note: |\n    "+c.answer+"\n"), 0o644)); err != nil {
			t.Fatal(err)
		}
		verified(runDir, t.TempDir(), "answered")
		s, err := settings(runDir)
		if err != nil {
			t.Fatal(err)
		}
		var got Review
		if err := readJSON(filepath.Join(runDir, "out", "review.json"), &got); err != nil {
			t.Fatal(err)
		}
		if got.Status != c.status || len(got.Findings) < 2 || got.Findings[0].Level != c.level || !strings.Contains(got.Findings[0].Message, c.says) ||
			!strings.HasPrefix(got.Findings[0].Message, "Important: divides by zero") {
			t.Errorf("%q: review %+v", c.answer, got)
		}
		if blocks := slices.ContainsFunc(got.Record.Blocks, func(b Block) bool { return b.Lens == f.Lens }); blocks != (c.level == "") || s.blocking(got.Change[0]) != (c.level == "") {
			t.Errorf("%q: record's blocks %+v, change %+v", c.answer, got.Record.Blocks, got.Change[0])
		}
		if c.status == "pass" && strings.Contains(got.Summary, "the author fixes what blocks") {
			t.Errorf("%q: summary %q still asks a fix", c.answer, got.Summary)
		}
		if added := strings.Contains(c.answer, "BLOCK"); added != slices.ContainsFunc(got.Findings, func(x verdict.Finding) bool {
			return x.Rule == "verifier" && x.Where == "b.go:1" && x.Level == "" && strings.HasPrefix(x.Message, "Important: b breaks")
		}) {
			t.Errorf("%q: findings %+v", c.answer, got.Findings)
		}
	}
}
