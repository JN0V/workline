package tester

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// decidedAfterSilence prepares the tester's answer on a Draft whose
// objection's thread ends with a person's word, the line's call on a
// silent objection on the issue or not (#2590), and says the decision
// the answer reads.
func decidedAfterSilence(t *testing.T, called bool) string {
	t.Helper()
	return decidedAt(t, called, "", "")
}

// decidedAt is decidedAfterSilence with the forge's times of the call,
// on the issue, and of the person's word, in the thread; "" undated.
func decidedAt(t *testing.T, called bool, callAt, wordAt string) string {
	t.Helper()
	const bot = "workline-bot"
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tests", "t.sh"), []byte("test \"$(mul 2 3)\" = 6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := draftRecord{Issue: 3, Files: map[string]string{"tests/t.sh": "abc1234"}}
	var issueComments []forge.FakeComment
	if called {
		issueComments = append(issueComments, forge.FakeComment{Body: "@alice, " + testmark.DecideAsk + ".\n\n" + testmark.CallMarker("7"), Created: callAt})
	}
	state := forge.FakeState{
		Issues: []forge.FakeItem{{ID: 3, Title: "Multiply", Author: "alice", Labels: []string{"workline:ready"}, Comments: issueComments,
			Body: "## Need\n\nMultiply.\n\n## Validation\n\n- **Two by three:** Given the library, When I multiply 2 by 3, Then I get 6.\n"}},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: testmark.TestsBranch + "3", Labels: []string{},
			Comments: []forge.FakeComment{{Body: rec.body() + "\n" + forge.Marker("sticky=tester/"+testmark.DraftRecordKey), Author: bot}},
			Threads: []forge.FakeThread{{ID: "7", Path: "tests/t.sh", Line: 1, Author: "builder",
				Body: testmark.ObjectionWord + "\n- test: tests/t.sh\n- scenario: Two by three\n- kind: over-specified\n- why: too strict",
				Replies: []forge.FakeComment{
					{Body: "Kept.\n\n" + testmark.AnswerMark, Author: bot},
					{Body: "still no", Author: "builder"},
					{Body: "Read the number, not its spaces.", Author: "maintainer", Insider: true, Created: wordAt},
				}}}}},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	fakePath := filepath.Join(t.TempDir(), "forge.json")
	run := filepath.Join(t.TempDir(), "run")
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(run, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string][]byte{fakePath: data, filepath.Join(run, "in", "settings.json"): []byte("{}")} {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("WORKLINE_TARGET", "merge-request:1")
	t.Setenv("WORKLINE_FORGE", "fake:"+fakePath)
	if code := answerPre(run, dir, Settings{}); code != 0 {
		t.Fatalf("answerPre exited %d, want a task for the agent", code)
	}
	raw, err := os.ReadFile(filepath.Join(run, "in", answerFile))
	if err != nil {
		t.Fatal(err)
	}
	var a answer
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if a.Mode != modeAgent {
		t.Fatalf("mode %q, want the agent's", a.Mode)
	}
	return a.Decided
}

// The person's answer goes on: once the line asked a person on a silent
// objection, their word in the thread is the decision the tester follows.
func TestPersonsWordAfterTheSilentCallIsTheDecision(t *testing.T) {
	if got := decidedAfterSilence(t, true); got != "Read the number, not its spaces." {
		t.Fatalf("decided %q, want the person's word", got)
	}
}

// With no call, a person's word in the thread is read as today: no
// decision, before the product owner settled it.
func TestPersonsWordWithNoCallIsNoDecision(t *testing.T) {
	if got := decidedAfterSilence(t, false); got != "" {
		t.Fatalf("decided %q with no call on the issue, want none", got)
	}
}

// A person's word written before the call is none: the call asked past it.
func TestPersonsWordBeforeTheSilentCallIsNoDecision(t *testing.T) {
	if got := decidedAt(t, true, "2026-12-01T21:00:00Z", "2026-11-30T10:00:00Z"); got != "" {
		t.Fatalf("decided %q by a word before the call, want none", got)
	}
	if got := decidedAt(t, true, "2026-12-01T21:00:00Z", "2026-12-02T10:00:00Z"); got != "Read the number, not its spaces." {
		t.Fatalf("decided %q by a word after the call, want it", got)
	}
}
