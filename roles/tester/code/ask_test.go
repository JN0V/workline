package tester

import (
  "encoding/json"
  "fmt"
  "os"
  "path/filepath"
  "strings"
  "testing"

  "github.com/JN0V/workline/internal/backlog"
  "github.com/JN0V/workline/internal/forge"
  "github.com/JN0V/workline/internal/intent"
  "github.com/JN0V/workline/internal/work"
)

// askDir is a run folder for the tester on the repository given: its
// in and out folders, and the settings of a project whose tests are
// shell scripts.
func askDir(t *testing.T, repo string) string {
  t.Helper()
  runDir := t.TempDir()
  for _, d := range []string{"in", "out"} {
    if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
      t.Fatal(err)
    }
  }
  settings, err := json.Marshal(map[string]any{"test-command": gradleLike("1"), "test-report": "junit.xml", "test-paths": []string{"**/test_*.sh"}})
  if err != nil {
    t.Fatal(err)
  }
  if err := os.WriteFile(filepath.Join(runDir, "in", "settings.json"), settings, 0o644); err != nil {
    t.Fatal(err)
  }
  return runDir
}

// askPost runs the tester's post on an issue waiting for its tests, whose
// agent wrote no test and answered with one note. It returns the post's
// exit, the labels the run adds (all its label intentions' `add`, as
// text) and the bodies of the comments it writes on the issue.
func askPost(t *testing.T, note string) (code int, added string, said []string) {
  t.Helper()
  repo, base := guardBase(t)
  for k, v := range map[string]string{"WORKLINE_AI": "fake:tester", "WORKLINE_AGENT_ANSWERED": "true",
    "WORKLINE_AGENT_UNREAD": "", "WORKLINE_AGENT_REFUSED": "", "WORKLINE_AGENT_OVER_BUDGET": ""} {
    t.Setenv(k, v)
  }
  runDir := askDir(t, repo)
  issue := task{Issue: 7, Title: "Export sales", Base: base, Labels: []string{backlog.LabelNeedsTests}, Text: "Export the sales.", Scenarios: []work.Scenario{
    {Name: "Export three rows", Text: "Given three sales, When Ann exports, Then she counts three rows."},
  }}
  data, err := json.Marshal(issue)
  if err != nil {
    t.Fatal(err)
  }
  if err := os.WriteFile(filepath.Join(runDir, "in", taskFile), data, 0o644); err != nil {
    t.Fatal(err)
  }
  if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), []intent.Intention{{Kind: "note", Value: note}}); err != nil {
    t.Fatal(err)
  }
  code = Post(runDir, repo)
  intents, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
  if err != nil {
    t.Fatalf("Post = %d, its intentions unread: %v", code, err)
  }
  for _, in := range intents {
    m, _ := in.Value.(map[string]any)
    switch in.Kind {
    case "label":
      added += fmt.Sprint(m["add"]) + " "
    case "comment":
      said = append(said, fmt.Sprint(m["body"]))
    }
  }
  return code, added, said
}

// Missing fixture asked.
// Given a test that needs a fixture the tester may not write, when its
// agent answers with a question instead of a test, then the issue goes
// back to refine with a comment on it naming the fixture, and the
// tester does not hand it on with no test.
func TestAskMissingFixtureIsAQuestionToTheProductOwner(t *testing.T) {
  code, added, said := askPost(t, "question: the test needs the fixture `testdata/sales-export.csv`, a file I may not write: "+
    "may the product owner give it, or say where the project keeps it?")
  if code != 0 {
    t.Errorf("Post = %d, want 0: the question is applied", code)
  }
  if !strings.Contains(added, backlog.LabelToRefine) {
    t.Errorf("labels added %q: the issue does not go back to refine, the product owner's state", added)
  }
  body := strings.Join(said, "\n")
  if !strings.Contains(body, "testdata/sales-export.csv") {
    t.Errorf("no comment on the issue names the fixture:\n%s", body)
  }
  if strings.Contains(body, backlog.ProofMark) || strings.Contains(body, "no acceptance test applies") {
    t.Errorf("the question is recorded as no test possible:\n%s", body)
  }
}

// Unclear channel asked.
// Given two channels the Then could be read on, when the tester cannot
// tell which, then it asks the product owner on the issue, naming both,
// and the issue goes back to refine.
func TestAskUnclearChannelNamesBoth(t *testing.T) {
  code, added, said := askPost(t, "question: the Then could be read on the issue's comment or on the pull request's description: which one does it mean?")
  if code != 0 {
    t.Errorf("Post = %d, want 0: the question is applied", code)
  }
  if !strings.Contains(added, backlog.LabelToRefine) {
    t.Errorf("labels added %q: the issue does not go back to refine, the product owner's state", added)
  }
  body := strings.Join(said, "\n")
  for _, channel := range []string{"the issue's comment", "the pull request's description"} {
    if !strings.Contains(body, channel) {
      t.Errorf("the question on the issue does not name %q:\n%s", channel, body)
    }
  }
  if strings.Contains(body, backlog.ProofMark) {
    t.Errorf("the question is recorded as a proof kind:\n%s", body)
  }
}

// Answer then test.
// Given the tester asked its question and the product owner answered it
// in a comment, when the tester runs again on the issue, back in its
// tests, then the comments, the answer among them, are given to its
// agent, which writes the test from them.
func TestAnswerToTheQuestionIsGivenToTheAgent(t *testing.T) {
  repo, _ := guardBase(t)
  runDir := askDir(t, repo)
  asked := backlog.Said("The tester", "asks the product owner a question", "the test needs the fixture `testdata/sales-export.csv`, a file it may not write", "the product owner answers") +
    "\n<!-- workline:sticky=tester/issue -->"
  answer := "The fixture is `testdata/sales-export.csv`, with exactly three rows of sales; write it in the test itself."
  data, err := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{{
    ID: 7, Title: "Export sales", Author: "ann", Insider: true, Labels: []string{backlog.LabelNeedsTests},
    Body:     "## Need\n\nAnn exports the sales.\n\n## Validation\n\n- **Export three rows:** Given three sales, When Ann exports, Then she counts three rows.\n",
    Comments: []forge.FakeComment{{Body: asked, Own: true}, {Body: answer, Author: "ann", Insider: true}},
  }}})
  if err != nil {
    t.Fatal(err)
  }
  state := filepath.Join(t.TempDir(), "forge.json")
  if err := os.WriteFile(state, data, 0o644); err != nil {
    t.Fatal(err)
  }
  t.Setenv("WORKLINE_EVENT", "")
  t.Setenv("WORKLINE_AI", "")
  t.Setenv("WORKLINE_TARGET", "issue:7")
  t.Setenv("WORKLINE_FORGE", "fake:"+state)
  t.Setenv("WORKLINE_OPEN_MERGE_REQUESTS", "1")
  if code := Pre(runDir, repo); code != 0 {
    said, _ := os.ReadFile(filepath.Join(runDir, "out", "verdict.yaml"))
    t.Fatalf("Pre = %d, want 0: the agent is asked; its verdict:\n%s", code, said)
  }
  text, err := os.ReadFile(filepath.Join(runDir, "in", "task.md"))
  if err != nil {
    t.Fatalf("no task for the agent: %v", err)
  }
  if !strings.Contains(string(text), "with exactly three rows of sales") {
    t.Errorf("the product owner's answer is not in the task given to the agent:\n%s", text)
  }
}

// No test possible stays.
// Given a scenario no test can check, a person's look, when the tester's
// agent answers `proof: none`, then the issue moves on to the developer,
// its comment saying no acceptance test applies, and it is not sent
// back to refine.
func TestNoTestPossibleStaysProofNone(t *testing.T) {
  code, added, said := askPost(t, "proof: none — whether the page looks calm is a person's look, no test can check it")
  if code != 0 {
    t.Errorf("Post = %d, want 0", code)
  }
  if !strings.Contains(added, backlog.LabelReady) || strings.Contains(added, backlog.LabelToRefine) {
    t.Errorf("labels added %q: the issue goes on to ready, not back to refine", added)
  }
  body := strings.Join(said, "\n")
  for _, want := range []string{"no acceptance test applies", "workline:" + backlog.ProofMark, "a person's look"} {
    if !strings.Contains(body, want) {
      t.Errorf("the tester's comment lacks %q:\n%s", want, body)
    }
  }
}
