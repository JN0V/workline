package reviewer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/jsonfile"
)

// parseRefusal is what the engine hands post as the reason when the verifier's
// answer does not read as a list of proposals: not "answered".
const parseRefusal = "agent answered without valid proposals: expected a YAML list of proposals (yaml: line 3: mapping values are not allowed in this context)"

// recordRaw records a verifier's raw answer, as the engine leaves it in
// out/shadow/out/agent-answer.txt when its text did not read as a list of
// proposals (no intentions.yaml), and returns the summary line said and the
// record kept.
func recordRaw(t *testing.T, raw, why string) (said string, record string, v Review) {
	t.Helper()
	runDir := t.TempDir()
	dir := filepath.Join(runDir, "out", "shadow")
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "out"), 0o755),
		writeJSON(filepath.Join(runDir, "out", "review.json"), Review{Status: "block", Summary: "1 finding", Verifier: &Verified{}}),
		os.WriteFile(filepath.Join(dir, "out", "agent-answer.txt"), []byte(raw), 0o644)); err != nil {
		t.Fatal(err)
	}
	if code := verified(runDir, why); code != 0 {
		t.Fatalf("exit %d", code)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "said"))
	if err := jsonfile.Read(filepath.Join(runDir, "out", "review.json"), &v); err != nil {
		t.Fatal(err)
	}
	rec, _ := json.Marshal(v.Verifier)
	return string(b), string(rec), v
}

// Given a verifier answer whose first lines are prose, then a valid
// `- note: |` list, When the reviewer records it, Then the summary counts
// its BLOCK line: a raw answer of the measure, opening on prose with a
// colon in it, that the engine refused as no answer. Its KEEP and DROP
// lines, of a first review no reader is shown any more, read as nothing.
func TestVerifierAnswerAfterProse(t *testing.T) {
	for _, c := range []struct{ name, raw, said string }{
		{"first",
			"I read the change against the issue.\nThe first point holds on the code.\nVerdict: one point stands, one does not.\n\n" +
				"- note: |\n    KEEP C1 — divides by zero when the list is empty\n    DROP C2 — not this change's\n    BLOCK a/b.go:3 — the Verification's test is missing\n",
			"the reader: 1 blocking, 0 warnings"},
	} {
		said, record, v := recordRaw(t, c.raw, parseRefusal)
		if !strings.HasPrefix(said, c.said) || strings.Contains(record, "no-answer") || v.Status != "block" || v.Summary != "1 finding" {
			t.Errorf("%s: said %q, recorded %s, review %+v, want %q", c.name, said, record, v, c.said)
		}
	}
}

// Given a verifier answer of prose only, When the reviewer records it, Then
// the summary says the verifier gave no answer, as today.
func TestVerifierAnswerOfProseOnlyGivesNoAnswer(t *testing.T) {
	raw := "I could not decide.\nThe review reads fine to me.\nVerdict: unclear, see above.\n"
	said, record, v := recordRaw(t, raw, parseRefusal)
	if !strings.HasPrefix(said, "the reader gave no answer: ") || !strings.Contains(said, "expected a YAML list of proposals") ||
		!strings.Contains(record, `"no-answer":"agent answered without valid proposals`) || v.Status != "block" {
		t.Errorf("said %q, recorded %s, review %+v", said, record, v)
	}
}
