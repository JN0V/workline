package line

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	wlclock "github.com/JN0V/workline/internal/clock"
	"github.com/JN0V/workline/internal/engine"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/kit/testmark"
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
	return askSilent(&Result{}, f, engine.Options{Repo: repo}, mrs[0], threads)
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
