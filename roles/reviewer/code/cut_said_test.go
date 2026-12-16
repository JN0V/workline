package reviewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// Cut said on the verifier's read again: Given a point the verifier
// added at an earlier head, and a person's comment on the merge request
// longer than issue-lines-max, When the verifier is given what is said
// of the change again, Then the review says the cut to the person too,
// once, as a run of the whole change does.
func TestVerifierReadAgainSaysItsCuts(t *testing.T) {
	repo := gitRepo(t, map[string]string{"a.go": "package a\n"})
	run, commit := gitSteps(t, repo)
	base := run("rev-parse", "HEAD")
	head := commit("a.go", "package a\n\nvar B = 1\n")
	var long []string
	for i := range 30 {
		long = append(long, "point "+string(rune('a'+i%26)))
	}
	forgeFile := filepath.Join(t.TempDir(), "forge.json")
	if err := os.WriteFile(forgeFile, []byte(`{"issues": [], "merge-requests": [{"id": 7, "branch": "change", "title": "z", "labels": [], "comments": [
		{"body": "`+strings.Join(long, `\n`)+`", "author": "owner", "insider": true}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKLINE_APP_ID", "")
	t.Setenv("WORKLINE_FORGE", "fake:"+forgeFile)
	t.Setenv("WORKLINE_TARGET", "merge-request:7")
	t.Setenv("WORKLINE_AI_WAITS", "")
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := state{Base: base, From: base, Head: head, Standing: []Block{{Lens: verifierLens, At: base, Where: "a.go:1"}}}
	s := Settings{IssueLinesMax: 12, TestimonyLines: 1000}
	for range 2 { // the verifier's read, then a run of the whole change in the same run
		if err := st.verifierReads(runDir, repo, s); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	for _, f := range st.Advisories {
		if f.Rule == verdict.CutRule && strings.Contains(f.Message, "what the people of the project said") {
			n++
		}
	}
	if n != 1 || !strings.Contains(st.People, "past issue-lines-max") {
		t.Errorf("advisories %+v, people %q: want the people's cut said once", st.Advisories, st.People)
	}
}

// A block taken for answered is said: Given a lens's block whose quoted
// cause the change no longer holds, When the next review reads what
// still stands, Then the block is gone and the review says it was taken
// as answered, and why.
func TestStandingSaysABlockTakenAsAnswered(t *testing.T) {
	repo := gitRepo(t, map[string]string{"a.go": "package a\n"})
	run, _ := gitSteps(t, repo)
	head := run("rev-parse", "HEAD")
	st := state{Base: head, From: head, Head: head}
	s := Settings{AIFindings: Gate{All: "block"}}
	kept, answered := standing(repo, s, st, []Block{{Lens: "correctness", At: "abc", Where: "a.go:3", Title: "Important: b breaks", Cause: Quote{Path: "a.go", Quote: "var B = 1"}}})
	if len(kept) != 0 || len(answered) != 1 || answered[0].Rule != "block-answered" || !strings.Contains(answered[0].Message, "var B = 1") {
		t.Errorf("kept %+v, said %+v: want the block gone and said", kept, answered)
	}
}

// A long line read: Given a call kept on a line of two megabytes, When
// what the run spent is read, Then that call and the one after it count.
func TestSpentReadsALongLine(t *testing.T) {
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	long := `{"task":"verify","model":"m","tokens-in":5,"tokens-out":1,"note":"` + strings.Repeat("x", 2<<20) + `"}` + "\n"
	if err := os.WriteFile(filepath.Join(runDir, "out", "calls.jsonl"), []byte(long+`{"task":"verify","model":"m","tokens-in":7,"tokens-out":1}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := spent(runDir, state{}, candidates{}); len(got) != 2 {
		t.Errorf("spent %+v: want both calls", got)
	}
}
