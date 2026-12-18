package developer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// weeklyLimit is the call a claude at its weekly limit leaves in the run's
// calls: one turn of its own words, no token, no tool, the failure told.
const weeklyLimit = `{"agent":"claude","turns":1,"failed":"agent unavailable: claude failed: You've hit your weekly limit"}`

// postedRound runs the review round r in repo, its agent's calls as given
// and its answer empty, and says the rules of the verdict it wrote and the
// record it leaves on the pull request: the one the round wrote, else
// before, the one already there.
func postedRound(t *testing.T, repo string, r round, before devmark.Act, calls ...string) (rules []string, after devmark.Act) {
	t.Helper()
	return postedRoundSaying(t, repo, r, before, "[]\n", calls...)
}

// postedRoundSaying is postedRound with its agent's intentions, as YAML.
func postedRoundSaying(t *testing.T, repo string, r round, before devmark.Act, intentions string, calls ...string) (rules []string, after devmark.Act) {
	t.Helper()
	runDir := t.TempDir()
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, v := range map[string]any{roundFile: r, boundsFile: Bounds{Issue: r.Record.Issue, Scope: []string{"src/lib.go"}}} {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runDir, "in", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(runDir, "out", "intentions.yaml"), []byte(intentions), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(calls) > 0 {
		data := []byte(calls[0])
		for _, c := range calls[1:] {
			data = append(data, '\n')
			data = append(data, c...)
		}
		if err := os.WriteFile(filepath.Join(runDir, "out", "calls.jsonl"), append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if code := reviewPost(runDir, repo, Settings{Rounds: 3}); code != 0 {
		t.Fatalf("reviewPost exited %d", code)
	}

	v, err := verdict.Read(filepath.Join(runDir, "out", "verdict.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range v.Findings {
		rules = append(rules, f.Rule)
	}
	after = before
	out, err := intent.Read(filepath.Join(runDir, "out", "intentions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range out {
		m, ok := in.Value.(map[string]any)
		if !ok || in.Kind != "comment" || m["sticky"] != devmark.RecordKey {
			continue
		}
		body, _ := m["body"].(string)
		a, read := devmark.ReadAct(body)
		if !read {
			t.Fatalf("the record the round wrote does not read:\n%s", body)
		}
		after = a
	}
	return rules, after
}

// Agent unreachable
// Given a pull request sent back with a comment,
// When the developer's round starts and the agent call fails with `agent
// unavailable: claude failed: You've hit your weekly limit`,
// Then the pull request's round count does not move and no "the round is
// counted, nothing pushed" record is written.
func TestRoundNotCountedWhenTheAgentIsUnavailable(t *testing.T) {
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	before := devmark.Act{Act: "code", Issue: 3, Round: 1}
	r := round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: before,
		Heard: []string{"502"},
		Asked: []devmark.Asked{{Key: "person|502", Where: "@dana", Holds: "a person", Text: "Please also handle the empty list."}}}

	rules, after := postedRound(t, repo, r, before, weeklyLimit)

	if after.Round != before.Round || len(after.Rounds) != len(before.Rounds) {
		t.Errorf("the record after the failed round: round %d with %d rounds listed, want it unmoved at %d with %d", after.Round, len(after.Rounds), before.Round, len(before.Rounds))
	}
	if slices.Contains(rules, "no-code") {
		t.Errorf("the verdict says the round is counted, nothing pushed (no-code): %v", rules)
	}
}

// Send-back kept
// Given that failed round,
// When the next run starts,
// Then it asks the agent again for the same send-back, which is still
// unanswered.
func TestSendBackStaysAskedAfterAFailedRound(t *testing.T) {
	f := threadForge(t, nil, []forge.FakeComment{
		{Body: "Please also handle the empty list.", Author: "dana", Insider: true, ID: "502"},
	})
	kept, err := forge.ReadKept(f, forge.Target{Kind: "merge-request", ID: 2})
	if err != nil {
		t.Fatal(err)
	}
	before := devmark.Act{Act: "code", Issue: 1}
	mr := forge.MergeRequest{ID: 2, Branch: "workline/developer/1"}
	first, _, err := readAsked(f, kept, t.TempDir(), before, mr, "")
	if err != nil {
		t.Fatal(err)
	}
	if keys := askedPeople(first); !slices.Equal(keys, []string{"person|502"}) {
		t.Fatalf("the send-back is not asked by the first round: %v", keys)
	}

	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	first.Branch, first.At = mr.Branch, "HEAD"
	_, after := postedRound(t, repo, first, before, weeklyLimit)

	second, _, err := readAsked(f, kept, t.TempDir(), after, mr, "")
	if err != nil {
		t.Fatal(err)
	}
	if keys := askedPeople(second); !slices.Equal(keys, []string{"person|502"}) {
		t.Errorf("the next run asks %v, want the same send-back, person|502, asked again", keys)
	}
}

// Agent answered with no fix
// Given an agent that answers, a note, but pushes nothing,
// When the round ends,
// Then the round is still counted, as today. (One that says nothing
// on a block is asked once more first: round-silent.)
func TestRoundStillCountedWhenTheAgentAnswersWithNoFix(t *testing.T) {
	repo := gitRepo(t, map[string]string{"src/lib.go": "package lib\n"})
	before := devmark.Act{Act: "code", Issue: 3, Round: 1}
	r := round{MR: 5, Branch: "workline/developer/3", At: "HEAD", Record: before,
		Asked: []devmark.Asked{{Key: "correctness|src/lib.go|wrong", Lens: "correctness", Where: "src/lib.go:1", Holds: "blocks", Text: "wrong"}}}

	rules, after := postedRoundSaying(t, repo, r, before, "- note: the finding is wrong, src/lib.go is right as it is\n", `{"agent":"claude","turns":4,"tokens-in":900,"tokens-out":120}`)

	if after.Round != before.Round+1 {
		t.Errorf("the record after an answer with no fix: round %d, want %d, counted", after.Round, before.Round+1)
	}
	if !slices.Contains(rules, "no-code") {
		t.Errorf("the verdict lacks the no-code finding: %v", rules)
	}
}
