package states

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// byAuthor is the local forge with an author on the issues it reads, which
// the local forge keeps none of.
type byAuthor struct {
	*forge.Local
	author string
}

func (f byAuthor) Issue(id int) (*forge.Issue, error) {
	is, err := f.Local.Issue(id)
	if err == nil {
		is.Author = f.author
	}
	return is, err
}

// calledIssue opens an issue on a local forge in a temporary repository,
// its author as given, with a routing to write on it.
func calledIssue(t *testing.T, author string) (forge.Forge, int, *routing.Config, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "") // in CI, the local forge refuses writes
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	l := &forge.Local{Repo: repo}
	id, err := l.OpenIssue("An issue", "Its body.", forge.Marker("run=1"))
	if err != nil {
		t.Fatal(err)
	}
	return byAuthor{Local: l, author: author}, id, lineConfig(t, "routing: {events: {issue: [developer]}}\n"), repo
}

// blockCalls are the comments of an issue that are calls (a new comment per
// block), and the state comments among them.
func blockCalls(t *testing.T, f forge.Forge, id int) (calls, states []string) {
	t.Helper()
	comments, err := f.(forge.Backlog).Comments(forge.Target{Kind: "issue", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range comments {
		if strings.Contains(c, "workline:call=") {
			calls = append(calls, c)
		}
		if strings.Contains(c, forge.Marker("sticky="+recordKey)) {
			states = append(states, c)
		}
	}
	return calls, states
}

const noCodeWhy = "the developer's agent wrote no code on this issue and its claim passed its hours with its body unchanged"

func blockWrite(id int, since string) StateWrite {
	return StateWrite{Issue: id, Blocked: noCodeWhy,
		Record: Record{State: BlockedState, From: "doing", Body: "abc", Since: since, Why: noCodeWhy}}
}

// A block is a call:
// Given an issue a person opened, which the line blocks for a person with
// no call set by the site that blocks it,
// When the block is written,
// Then one new comment names the author, says why and what lifts it, and
// the state comment is edited.
func TestBlockIsACall(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "mia")
	if err := writeState(f, cfg, repo, blockWrite(id, "2026-11-27T10:00:00Z"), "developer"); err != nil {
		t.Fatal(err)
	}
	calls, states := blockCalls(t, f, id)
	if len(calls) != 1 {
		t.Fatalf("one block: %d calls, want 1", len(calls))
	}
	call := calls[0]
	if !strings.Contains(call, "@mia") {
		t.Errorf("the call does not name the author: %s", call)
	}
	if !strings.Contains(call, noCodeWhy) {
		t.Errorf("the call does not say why: %s", call)
	}
	if lower := strings.ToLower(call); !strings.Contains(lower, "label") && !strings.Contains(lower, "move") {
		t.Errorf("the call does not say what lifts the block: %s", call)
	}
	if len(states) != 1 || !strings.Contains(states[0], noCodeWhy) {
		t.Errorf("the state comment is not written with the block: %q", states)
	}
}

// Blocked again:
// Given a person lifted a block and nothing else changed,
// When the line blocks the issue again for the same reason,
// Then a new comment says so again.
func TestBlockedAgainSaysSoAgain(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "mia")
	if err := writeState(f, cfg, repo, blockWrite(id, "2026-11-27T10:00:00Z"), "developer"); err != nil {
		t.Fatal(err)
	}
	if err := writeState(f, cfg, repo, blockWrite(id, "2026-11-28T10:00:00Z"), "developer"); err != nil {
		t.Fatal(err)
	}
	calls, states := blockCalls(t, f, id)
	if len(calls) != 2 {
		t.Fatalf("two blocks for the same reason: %d calls, want 2", len(calls))
	}
	for _, c := range calls {
		if !strings.Contains(c, "@mia") || !strings.Contains(c, noCodeWhy) {
			t.Errorf("a call that does not name the author and say why: %s", c)
		}
	}
	if len(states) != 1 {
		t.Errorf("the state comment is one, edited: %d", len(states))
	}
}

// Said once a block:
// Given a block already said,
// When the same write is retried, or the line runs again on the blocked
// issue,
// Then no new comment appears.
func TestBlockSaidOnce(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "mia")
	w := blockWrite(id, "2026-11-27T10:00:00Z")
	if err := writeState(f, cfg, repo, w, "developer"); err != nil {
		t.Fatal(err)
	}
	if err := writeState(f, cfg, repo, w, "developer"); err != nil { // the same write, retried
		t.Fatal(err)
	}
	seen := w
	seen.Blocked, seen.Seen = "", "blocked: it waits for a person"
	if err := writeState(f, cfg, repo, seen, ""); err != nil { // the line runs again on it
		t.Fatal(err)
	}
	if calls, _ := blockCalls(t, f, id); len(calls) != 1 {
		t.Fatalf("a block said, written again and seen again: %d calls, want 1", len(calls))
	}
}

// Not a person's:
// Given an issue blocked on its size, which the product owner reads at once,
// When the block is written,
// Then the state comment is edited and no new comment appears.
func TestSizeBlockForTheProductOwnerIsNoCall(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "mia")
	size := "the developer's run on it is too big for its context: prompt too large"
	w := StateWrite{Issue: id, Blocked: size,
		Record: Record{State: BlockedState, From: "doing", Body: "abc", Since: "2026-11-27T10:00:00Z", Why: size, SizeOf: "developer"}}
	if err := writeState(f, cfg, repo, w, "developer"); err != nil {
		t.Fatal(err)
	}
	calls, states := blockCalls(t, f, id)
	if len(calls) != 0 {
		t.Errorf("a size block the product owner reads: %d calls, want none: %q", len(calls), calls)
	}
	if len(states) != 1 || !strings.Contains(states[0], size) {
		t.Errorf("the state comment is not edited with the size: %q", states)
	}
}

// The size question dropped:
// Given an issue blocked on its size, whose product owner runs failed until
// their tries were spent,
// When the line gives up the question,
// Then one new comment names the author, says the size and the failures,
// and what lifts it.
func TestSizeQuestionDroppedIsACall(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "mia")
	size := "the developer's run on it is too big for its context: prompt too large"
	rec := Record{State: BlockedState, From: "doing", Body: "abc", Since: "2026-11-27T10:00:00Z", Why: size, SizeOf: "developer",
		Errors: &Errors{By: map[string]int{"run": ErrorBudget + 1}, Kind: "run", Said: "the agent crashed"}}
	_, spent, _ := sizeRetry(&Result{}, rec, id)
	if spent == nil {
		t.Fatal("the tries spent: the question not dropped")
	}
	if err := writeState(f, cfg, repo, *spent, record.Keeper); err != nil {
		t.Fatal(err)
	}
	calls, _ := blockCalls(t, f, id)
	if len(calls) != 1 {
		t.Fatalf("the question dropped: %d calls, want 1", len(calls))
	}
	call := calls[0]
	for _, w := range []string{"@mia", "too big for its context", "the agent crashed"} {
		if !strings.Contains(call, w) {
			t.Errorf("the call does not say %q: %s", w, call)
		}
	}
	if lower := strings.ToLower(call); !strings.Contains(lower, "label") && !strings.Contains(lower, "move") && !strings.Contains(lower, "split") && !strings.Contains(lower, "narrow") {
		t.Errorf("the call does not say what lifts the block: %s", call)
	}
}

// Nobody to name:
// Given an issue a bot opened,
// When it is blocked,
// Then the comment names nobody and the run does not fail.
func TestBlockOfABotsIssueNamesNobody(t *testing.T) {
	f, id, cfg, repo := calledIssue(t, "release-bot[bot]")
	if err := writeState(f, cfg, repo, blockWrite(id, "2026-11-27T10:00:00Z"), "developer"); err != nil {
		t.Fatalf("a bot's issue blocked: the write failed: %v", err)
	}
	calls, _ := blockCalls(t, f, id)
	if len(calls) != 1 {
		t.Fatalf("a bot's issue blocked: %d calls, want 1", len(calls))
	}
	if strings.Contains(calls[0], "@") {
		t.Errorf("the call names someone: %s", calls[0])
	}
	if !strings.Contains(calls[0], noCodeWhy) {
		t.Errorf("the call does not say why: %s", calls[0])
	}
}
