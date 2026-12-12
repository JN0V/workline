package states

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wlclock "github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/testmark"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// silentDraft is a forge whose issue 3, by author, has the tester's
// Draft 1 with one objection's thread, its last word, the developer's,
// at last; its CODEOWNERS names the settings' owner.
func silentDraft(t *testing.T, author, last string) (*forge.Fake, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CODEOWNERS"), []byte("/.workline/ @carol\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := forge.FakeState{
		Issues: []forge.FakeItem{{ID: 3, Title: "Multiply", Labels: []string{"workline:ready"}, Author: author}},
		MergeRequests: []forge.FakeItem{{ID: 1, Branch: testmark.TestsBranch + "3", Labels: []string{},
			Threads: []forge.FakeThread{{ID: "7", Path: "tests/t.sh", Line: 4, Author: "builder", Created: "2026-11-29T08:00:00Z",
				Body: testmark.ObjectionWord + "\n- test: tests/t.sh\n- scenario: Two\n- kind: over-specified\n- why: spaces may surround it",
				Replies: []forge.FakeComment{
					{Body: "Kept: the number alone.\n\n" + testmark.AnswerMark, Created: "2026-11-29T08:51:00Z"},
					{Body: "Still no: too strict.", Author: "builder", Created: last},
				}}}}},
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "forge.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &forge.Fake{Path: path, Repo: dir}, dir
}

func atClock(t *testing.T, now time.Time) {
	old := wlclock.Now
	wlclock.Now = func() time.Time { return now }
	t.Cleanup(func() { wlclock.Now = old })
}

func silentCalls(t *testing.T, f *forge.Fake) []string {
	t.Helper()
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: 3})
	if err != nil {
		t.Fatal(err)
	}
	return comments
}

func askOn(t *testing.T, f *forge.Fake, repo string) bool {
	t.Helper()
	mrs, err := f.ListMergeRequests()
	if err != nil || len(mrs) != 1 {
		t.Fatalf("the Draft: %v %v", mrs, err)
	}
	threads, err := f.Threads(1)
	if err != nil {
		t.Fatal(err)
	}
	return askSilent(&Result{}, f, runner.Options{Repo: repo}, mrs[0], threads, true)
}

// Silence asks a person: past 24 h with no word on either side, the
// issue gets the call naming its author, both sides' words, the thread,
// what to decide; asked once, a second run posts no other.
func TestSilentObjectionAsksTheAuthorOnce(t *testing.T) {
	f, repo := silentDraft(t, "alice", "2026-11-29T09:10:00Z")
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	if !askOn(t, f, repo) {
		t.Fatal("a silent objection, its answer run, asked no person")
	}
	calls := silentCalls(t, f)
	if len(calls) != 1 {
		t.Fatalf("issue comments %d, want the one call: %q", len(calls), calls)
	}
	for _, want := range []string{"@alice, " + testmark.DecideAsk, "> spaces may surround it", "> Kept: the number alone.", "> Still no: too strict.",
		"https://forge.example/merge-requests/1#thread-7", testmark.CallMarker("7")} {
		if !strings.Contains(calls[0], want) {
			t.Errorf("the call lacks %q:\n%s", want, calls[0])
		}
	}
	if strings.Contains(calls[0], "workline:tester-answer") {
		t.Errorf("the call quotes a mark:\n%s", calls[0])
	}
	if !askOn(t, f, repo) {
		t.Fatal("asked already: still said asked")
	}
	if n := len(silentCalls(t, f)); n != 1 {
		t.Fatalf("asked again: %d comments, want 1", n)
	}
}

// A bot's issue names the settings' owner, a maintainer.
func TestSilentObjectionOnABotsIssueAsksAMaintainer(t *testing.T) {
	f, repo := silentDraft(t, "workline-app[bot]", "2026-11-29T09:10:00Z")
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	askOn(t, f, repo)
	calls := silentCalls(t, f)
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "@carol, "+testmark.DecideAsk) {
		t.Fatalf("the call on a bot's issue, want it naming @carol: %q", calls)
	}
}

// A word resets the clock: 10 hours, nobody asked.
func TestRecentWordAsksNobody(t *testing.T) {
	f, repo := silentDraft(t, "alice", "2026-12-01T11:00:00Z")
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	if askOn(t, f, repo) {
		t.Fatal("a word 10 hours old: a person asked")
	}
	if n := len(silentCalls(t, f)); n != 0 {
		t.Fatalf("a word 10 hours old: %d comments on the issue, want none", n)
	}
}

// A second stall on the same thread: after the first call, a later word
// (a person's decision, the tester's answer, the developer's objection
// again) and a new day of silence, a person is asked again, anew, once.
func TestSecondStallOnAThreadAsksAgain(t *testing.T) {
	f, repo := silentDraft(t, "alice", "2026-11-29T09:10:00Z")
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	askOn(t, f, repo)
	if n := len(silentCalls(t, f)); n != 1 {
		t.Fatalf("the first stall: %d comments, want 1", n)
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var state forge.FakeState
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	// The forge dates the call: posted at the first reconcile.
	state.Issues[0].Comments[0].Created = "2026-12-01T21:00:00Z"
	th := &state.MergeRequests[0].Threads[0]
	th.Replies = append(th.Replies,
		forge.FakeComment{Body: "Changed: the test trims spaces.\n\n" + testmark.AnswerMark, Created: "2026-12-02T09:00:00Z"},
		forge.FakeComment{Body: "Still no: it must allow a newline too.", Author: "builder", Created: "2026-12-02T10:00:00Z"})
	if data, err = json.Marshal(state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	atClock(t, time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC))
	if !askOn(t, f, repo) {
		t.Fatal("a second stall asked no person")
	}
	calls := silentCalls(t, f)
	if len(calls) != 1 || !strings.Contains(calls[0], "> Still no: it must allow a newline too.") {
		t.Fatalf("the second stall, want one call, anew, on its last word: %q", calls)
	}
	data, _ = os.ReadFile(f.Path)
	_ = json.Unmarshal(data, &state)
	if n := state.Issues[0].Posted; n != 2 {
		t.Errorf("calls posted %d, want 2: the second edited in place mails nobody", n)
	}
	askOn(t, f, repo)
	if n := len(silentCalls(t, f)); n != 1 {
		t.Fatalf("the second stall asked again: %d comments", n)
	}
}

// setState rewrites the simulated forge's state of f through change.
func setState(t *testing.T, f *forge.Fake, change func(*forge.FakeState)) {
	t.Helper()
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var state forge.FakeState
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	change(&state)
	if data, err = json.Marshal(state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// refusedLast is Draft #2262's thread on PR #2429: the developer objects,
// the tester answers it lacks code, its rewrite is refused, and nothing
// after: the tester's word last.
func refusedLast(t *testing.T) (*forge.Fake, string) {
	f, repo := silentDraft(t, "alice", "2026-11-29T09:10:00Z")
	setState(t, f, func(s *forge.FakeState) {
		th := &s.MergeRequests[0].Threads[0]
		th.Created = "2026-11-29T10:57:00Z"
		th.Replies = []forge.FakeComment{
			{Body: "**Lacks code**: the runaway mutant's limit is not in the code given.\n" +
				testmark.Answered{Act: testmark.LacksCode, At: "abc1234"}.Line() + "\n\n" + testmark.AnswerMark, Created: "2026-11-29T11:04:00Z"},
			{Body: testmark.RefusedWord + ": the rewrite is not red on the base.\n\nThe objection goes on: reply in this thread.\n\n" + testmark.AnswerMark,
				Created: "2026-11-29T11:06:00Z"},
		}
	})
	return f, repo
}

// dueOn runs the reconcile's listing of the tester's Drafts on f.
func dueOn(t *testing.T, f *forge.Fake, repo string) *Result {
	t.Helper()
	res := &Result{}
	cfg := &routing.Config{Events: map[string][]string{"issue": {"tester", "developer"}}}
	answersDue(res, cfg, f, runner.Options{Repo: repo, Inputs: map[string]string{ReconcileInput: "list"}})
	return res
}

// Silence asks a person on the tester's side too: the tester's word last,
// its answer refused, 58 hours with no word: the reconcile asks the
// issue's author, quoting the objection and that refusal.
func TestSilenceAfterTheTestersRefusalAsksAPerson(t *testing.T) {
	f, repo := refusedLast(t)
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	dueOn(t, f, repo)
	calls := silentCalls(t, f)
	if len(calls) != 1 {
		t.Fatalf("the tester's refusal last, 58 h: issue comments %d, want the one call: %q", len(calls), calls)
	}
	for _, want := range []string{"@alice, " + testmark.DecideAsk, "> spaces may surround it", "> " + testmark.RefusedWord, "since 2026-11-29 11:06 UTC"} {
		if !strings.Contains(calls[0], want) {
			t.Errorf("the call lacks %q:\n%s", want, calls[0])
		}
	}
	dueOn(t, f, repo)
	if n := len(silentCalls(t, f)); n != 1 {
		t.Fatalf("asked again with nothing new: %d comments, want 1", n)
	}
}

// The tester's code lacked, last, is a silence too; its test kept, last,
// is the builder's turn, which its round takes: nobody asked.
func TestSilenceAfterTheTestersWord(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		asks bool
	}{
		"lacks code": {"**Lacks code**: the limit is not given.\n" + testmark.Answered{Act: testmark.LacksCode, At: "abc1234"}.Line() + "\n\n" + testmark.AnswerMark, true},
		"kept":       {"**Kept**: the number alone.\n" + testmark.Answered{Act: "kept", At: "abc1234"}.Line() + "\n\n" + testmark.AnswerMark, false},
		"blocked":    {"**Blocked**: objected to again.\n\n" + testmark.BlockedMark, false},
	} {
		t.Run(name, func(t *testing.T) {
			f, repo := silentDraft(t, "alice", "2026-11-29T09:10:00Z")
			setState(t, f, func(s *forge.FakeState) {
				th := &s.MergeRequests[0].Threads[0]
				th.Replies = []forge.FakeComment{{Body: c.body, Created: "2026-11-30T17:07:00Z"}}
			})
			atClock(t, time.Date(2026, 12, 2, 21, 0, 0, 0, time.UTC))
			dueOn(t, f, repo)
			if n := len(silentCalls(t, f)); (n == 1) != c.asks || n > 1 {
				t.Fatalf("the tester's word last (%s), 28 h: %d calls, want asked %v", name, n, c.asks)
			}
		})
	}
}

// fakeEdits is the simulated forge as one that posts no call anew: a
// sticky comment edited in place, as the local forge's.
type fakeEdits struct {
	forge.Forge
	forge.Backlog
}

func (e fakeEdits) Issue(id int) (*forge.Issue, error) { return e.Forge.Issue(id) }

// A forge that cannot post a call anew does not say a person is asked on
// a second stall: its call edited would mail nobody, and is left.
func TestSecondStallOnAForgeThatEditsSaysNoneMailed(t *testing.T) {
	f, repo := refusedLast(t)
	setState(t, f, func(s *forge.FakeState) {
		s.Issues[0].Comments = []forge.FakeComment{{Body: "@alice, " + testmark.DecideAsk + ".\n\n" + testmark.CallMarker("7"), Created: "2026-11-28T08:00:00Z"}}
	})
	atClock(t, time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC))
	mrs, _ := f.ListMergeRequests()
	threads, _ := f.Threads(1)
	res := &Result{}
	if !askSilent(res, fakeEdits{f, f}, runner.Options{Repo: repo}, mrs[0], threads, false) {
		t.Fatal("a second stall: not said asked before")
	}
	calls := silentCalls(t, f)
	if len(calls) != 1 || strings.Contains(calls[0], "refused") {
		t.Fatalf("the call edited, or another posted: %q", calls)
	}
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0].Message, "none is mailed") || strings.Contains(res.Findings[0].Message, ": a person is asked") {
		t.Fatalf("the finding, want it saying none is mailed: %+v", res.Findings)
	}
}
