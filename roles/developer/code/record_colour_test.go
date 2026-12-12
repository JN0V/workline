package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/runner/contract"
)

// No colour in a record
// Given a proof whose output holds colour codes,
// When the developer writes its record,
// Then the record holds the text without them.
func TestRecordHoldsNoColourCodes(t *testing.T) {
	testerGives(t,
		contract.TestOutcome{Passed: []string{"T.ok"}, Red: []string{"T.base"}, Exit: "exit status 1"},
		contract.TestOutcome{},
		&verdict.Finding{Rule: "proof-over-time", Where: "proof-seconds", Message: "\x1b[31mFAIL\x1b[0m stopped past its seconds"})
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(name string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(roundFile, round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: devmark.Act{Act: "code", Issue: 3},
		Asked: []devmark.Asked{{Key: "correctness|src/lib.go|wrong", Lens: "correctness", Where: "src/lib.go:1", Holds: "blocks", Text: "wrong"}}})
	writeJSON(boundsFile, Bounds{Issue: 3, Scope: []string{"src/lib.go"}})
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{{Kind: "patch", Value: libDiff}}); err != nil {
		t.Fatal(err)
	}

	if code := reviewPost(runDir, repo, Settings{Rounds: 3}); code != 0 {
		t.Fatalf("reviewPost exited %d", code)
	}

	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	record := ""
	for _, in := range out {
		if m, ok := in.Value.(map[string]any); ok && in.Kind == "comment" && m["sticky"] == devmark.RecordKey {
			record, _ = m["body"].(string)
		}
	}
	if record == "" {
		t.Fatalf("no record among the intentions: %+v", out)
	}
	for _, colour := range []string{"\x1b", `\u001b`, `\^[`, "[31m", "[0m"} {
		if strings.Contains(record, colour) {
			t.Errorf("the record holds the colour code %q:\n%s", colour, record)
		}
	}
	a, ok := devmark.ReadAct(record)
	if !ok {
		t.Fatalf("the record cannot be read:\n%s", record)
	}
	if !strings.Contains(record, "stopped past its seconds") || !strings.Contains(record, "FAIL") {
		t.Errorf("the record lost the proof's text (%+v):\n%s", a, record)
	}
}
