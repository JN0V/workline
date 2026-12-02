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

// parseRefusal is what the engine hands post as the reason when the verifier's
// answer does not read as a list of proposals: not "answered".
const parseRefusal = "agent answered without valid proposals: expected a YAML list of proposals (yaml: line 3: mapping values are not allowed in this context)"

// recordRaw records a verifier's raw answer, as the engine leaves it in
// out/shadow/out/agent-answer.txt when its text did not read as a list of
// proposals (no intentions.yaml), and returns the line the verifier's answer
// added to the review's summary, the record kept, and the review.
func recordRaw(t *testing.T, raw, why string) (said string, record string, v Review) {
	t.Helper()
	runDir := t.TempDir()
	dir := filepath.Join(runDir, "out", "shadow")
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755), os.MkdirAll(filepath.Join(runDir, "in"), 0o755),
		os.WriteFile(filepath.Join(runDir, "in", "settings.json"), []byte(`{"verifier": "shadow"}`), 0o644),
		writeJSON(filepath.Join(runDir, "in", "review-state.json"), state{}),
		writeJSON(filepath.Join(runDir, "in", "candidates.json"), candidates{}),
		writeJSON(filepath.Join(runDir, "out", "review.json"), Review{Status: "block", Summary: "1 finding", Verifier: &Verified{Shown: []string{"C1 correctness, at a.go:1: x", "C2 tests, at a.go:2: y"}}}),
		os.WriteFile(filepath.Join(dir, "out", "agent-answer.txt"), []byte(raw), 0o644)); err != nil {
		t.Fatal(err)
	}
	if code := verified(runDir, t.TempDir(), why); code != exitBlock {
		t.Fatalf("exit %d, want %d: the review blocked", code, exitBlock)
	}
	if err := readJSON(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(v.Summary, "1 finding; ") {
		t.Fatalf("summary %q: want the review's own, then the verifier's line", v.Summary)
	}
	rec, _ := json.Marshal(v.Verifier)
	return strings.TrimPrefix(v.Summary, "1 finding; "), string(rec), v
}

// Given a verifier answer whose first lines are prose, then a valid
// `- note: |` list, When the reviewer records it, Then the summary counts
// its KEEP, DROP and BLOCK lines and the point it adds blocks: the three raw
// answers of the measure, each opening on prose with a colon in it, that the
// engine refused as no answer.
func TestVerifierAnswerAfterProse(t *testing.T) {
	for _, c := range []struct{ name, raw, said string }{
		{"first",
			"I read the change against the issue.\nThe first point holds on the code.\nVerdict: one point stands, one does not.\n\n" +
				"- note: |\n    KEEP C1 — divides by zero when the list is empty\n    DROP C2 — not this change's\n    BLOCK a/b.go:3 — the Verification's test is missing\n",
			"verifier (shadow): 1 kept, 1 dropped, 1 added"},
		{"second",
			"Here is my verification of the review.\nChecked: the diff, the issue and the tests.\nResult: both points stand.\n\n" +
				"- note: |\n    KEEP C1 — the scenario is not proven\n    KEEP C2 — the message changed\n",
			"verifier (shadow): 2 kept, 0 dropped, 0 added"},
		{"third",
			"After reading the files.\nNothing here is blocking by itself.\nNote: the second point is outside this change.\n\n" +
				"- note: |\n    DROP C1 — already in the base\n    DROP C2 — outside the change\n",
			"verifier (shadow): 0 kept, 2 dropped, 0 added"},
	} {
		said, record, v := recordRaw(t, c.raw, parseRefusal)
		added := slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == verifierLens && f.Where == "a/b.go:3" })
		if !strings.HasPrefix(said, c.said) || strings.Contains(record, "no-answer") || v.Status != "block" || added != strings.Contains(c.raw, "BLOCK a/b.go:3") {
			t.Errorf("%s: said %q, recorded %s, review %+v, want %q", c.name, said, record, v, c.said)
		}
	}
}

// Given a verifier answer of prose only, When the reviewer records it, Then
// the summary says the verifier gave no answer, as today.
func TestVerifierAnswerOfProseOnlyGivesNoAnswer(t *testing.T) {
	raw := "I could not decide.\nThe review reads fine to me.\nVerdict: unclear, see above.\n"
	said, record, v := recordRaw(t, raw, parseRefusal)
	if !strings.HasPrefix(said, "the verifier gave no answer: ") || !strings.Contains(said, "expected a YAML list of proposals") ||
		!strings.Contains(record, `"no-answer":"agent answered without valid proposals`) || v.Status != "block" || len(v.Findings) != 0 {
		t.Errorf("said %q, recorded %s, review %+v", said, record, v)
	}
}
