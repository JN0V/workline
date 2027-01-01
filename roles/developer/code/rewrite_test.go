package developer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// A test dropped is taken out only on the issue's Draft's record read,
// that record no longer naming it (#2638).
func TestTakeRewritesDropsOnARecordReadOnly(t *testing.T) {
	asked := []devmark.Asked{{Key: "tester|tests/a.sh|dropped", Where: "tests/a.sh", Holds: testerHolds}}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/b.sh": "b1"}}); len(kept) != 1 || taken["tests/a.sh"] != "" || len(taken) != 1 {
		t.Errorf("a test the record dropped: kept %v, taken %v", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("no Draft read: kept %v, taken %v, want none", kept, taken)
	}
	if kept, taken := takeRewrites(asked, Bounds{Draft: 1, Blobs: map[string]string{"tests/a.sh": "a1"}}); len(kept) != 0 || len(taken) != 0 {
		t.Errorf("a test the record still names: kept %v, taken %v, want none", kept, taken)
	}
}

func TestTakenAcceptanceFollowsTheDraft(t *testing.T) {
	got := takenAcceptance([]string{"tests/base.sh", "tests/old.sh", "tests/zero.sh"}, map[string]string{"tests/old.sh": "", "tests/base.sh": "b1", "tests/new.sh": "n1"},
		Bounds{Issue: 3, Frozen: map[string]int{"tests/new.sh": 3, "tests/zero.sh": 3}})
	if want := []string{"tests/new.sh", "tests/zero.sh"}; !slices.Equal(got, want) {
		t.Errorf("takenAcceptance = %v, want %v", got, want)
	}
}

// The base's change to a frozen file, merged in clean, is no rewrite of
// the tester's while its branch is where the head took it from; a file
// the base renamed away is asked back.
func TestRewriteNotAskedWhereTheDraftDidNotMove(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "workline/tester/issue-1")
	if err := os.WriteFile(filepath.Join(repo, "spec.sh"), []byte("own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "test: own")
	tip := git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "workline/developer/1")
	if err := os.WriteFile(filepath.Join(repo, "spec.sh"), []byte("main\nown\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "-am", "main merged in")
	l := &forge.Local{Repo: repo}
	draft, err := l.OpenMergeRequest("workline/tester/issue-1", "main", "test: own", "Refs #1", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Comment(forge.Target{Kind: "merge-request", ID: draft}, fmt.Sprintf(`<!-- workline:tester-record {"issue":1,"base":"main","files":{"spec.sh":%q}} -->`, git("rev-parse", tip+":spec.sh")), forge.Marker("sticky=tester/"+testmark.DraftRecordKey)); err != nil {
		t.Fatal(err)
	}
	a := devmark.Act{Act: "code", Issue: 1, Acceptance: []string{"spec.sh"}}
	mr := forge.MergeRequest{Base: "main"}
	for from, want := range map[string]int{tip: 0, "": 1} {
		a.From = from
		if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || len(got) != want {
			t.Errorf("from %q: %d asked, %v; want %d", from, len(got), err, want)
		}
	}
	a.From = tip
	git("mv", "spec.sh", "core.sh")
	git("commit", "-q", "-m", "main merged in, the file renamed")
	if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || len(got) != 1 {
		t.Errorf("the file gone from the head: %d asked, %v; want 1", len(got), err)
	}
	// Frozen once, in neither branch now: asked, so that its record names it no more.
	a.Acceptance = []string{"gone.sh"}
	if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || !slices.ContainsFunc(got, letGo) {
		t.Errorf("a test dropped, out of the head already: asked %v, %v; want it let go", got, err)
	}
	// Its only test let go: the tester's file is asked still.
	a.Acceptance = nil
	if got, err := rewritesAsked(l, repo, a, mr, git("rev-parse", "HEAD")); err != nil || len(got) != 1 {
		t.Errorf("no frozen test left: %d asked, %v; want the tester's file", len(got), err)
	}
}

// A file of the base the tester's record no longer names is let go once
// its Draft holds it as the base it started from: back as the base the
// head holds has it, a later change of main kept. Never while the Draft
// still changes it, nor with no record read.
func TestFileTheDraftLeavesToTheBaseIsLetGo(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for name, c := range map[string]struct {
		draft    string // old.sh on the Draft
		head     string // old.sh on the developer's branch
		main     bool   // main's own change to old.sh, in the developer's branch
		taken    bool   // a round took the Draft as it is, the file left frozen
		unread   bool   // the Draft's record not read
		mainGone bool   // the base not in the clone
		want     string // old.sh as the round gives it back; "" kept frozen
	}{
		"as the base has it":              {draft: "older\n", head: "older\nadded\n", want: "older\n"},
		"with main's own change kept":     {draft: "older\n", head: "main\nolder\nadded\n", main: true, want: "main\nolder\n"},
		"left by a round before":          {draft: "older\n", head: "older\nadded\n", taken: true, want: "older\n"},
		"out of the head already":         {draft: "older\n", head: "older\n", want: "older\n"},
		"still changed by the Draft":      {draft: "older\nother\n", head: "older\nadded\n"},
		"the record unread":               {draft: "older\n", head: "older\nadded\n", unread: true},
		"the base not read in this clone": {draft: "older\n", head: "older\nadded\n", mainGone: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				out, err := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %s", args, out)
				}
				return strings.TrimSpace(string(out))
			}
			commit := func(file, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(repo, file), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				git("add", ".")
				git("commit", "-q", "--allow-empty", "-m", "test: "+file)
			}
			git("init", "-q", "-b", "main")
			commit("old.sh", "older\n")
			git("checkout", "-q", "-b", "workline/tester/issue-1")
			commit("old.sh", c.draft)
			commit("new.sh", "new\n")
			git("checkout", "-q", "main")
			if c.main {
				commit("old.sh", "main\nolder\n")
			}
			git("checkout", "-q", "-b", "workline/developer/1")
			commit("old.sh", c.head)
			l := &forge.Local{Repo: repo}
			draft, err := l.OpenMergeRequest("workline/tester/issue-1", "main", "test: own", "Refs #1", true)
			if err != nil {
				t.Fatal(err)
			}
			record := fmt.Sprintf(`<!-- workline:tester-record {"issue":1,"base":"main","files":{"new.sh":%q}} -->`, git("rev-parse", "workline/tester/issue-1:new.sh"))
			if c.unread {
				record = "No record."
			}
			if err := l.Comment(forge.Target{Kind: "merge-request", ID: draft}, record, forge.Marker("sticky=tester/"+testmark.DraftRecordKey)); err != nil {
				t.Fatal(err)
			}
			if c.mainGone {
				git("branch", "-q", "-D", "main")
			}
			a := devmark.Act{Act: "code", Issue: 1, Acceptance: []string{"old.sh"}}
			if c.taken {
				a.From = git("rev-parse", "workline/tester/issue-1")
			}
			got, err := rewritesAsked(l, repo, a, forge.MergeRequest{Base: "main"}, git("rev-parse", "HEAD"))
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(got, letGo)
			if i < 0 {
				if c.want != "" {
					t.Fatalf("old.sh not let go: %+v", got)
				}
				return
			}
			if c.want == "" {
				t.Fatalf("old.sh let go: %+v, want it kept frozen", got[i])
			}
			if back := git("cat-file", "blob", got[i].Detail); back != strings.TrimSpace(c.want) {
				t.Errorf("old.sh given back as %q, want %q", back, c.want)
			}
		})
	}
}

// A file the tester let go stays frozen in the round for another issue
// whose open Draft names it, as the bounds check reads it: no more this
// issue's own, and its agent is told whose it is.
func TestFileLetGoStaysFrozenForAnotherDraft(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	l := &forge.Local{Repo: t.TempDir()}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "base"}, {"checkout", "-q", "-b", "workline/tester/issue-1"},
		{"commit", "-q", "--allow-empty", "-m", "test: own"}, {"branch", "workline/tester/issue-2"}} {
		if out, err := exec.Command("git", append([]string{"-C", l.Repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	if _, err := l.Open("an issue", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	for issue, file := range map[int]string{1: "new.sh", 2: "old.sh"} {
		id, err := l.OpenMergeRequest(fmt.Sprintf("workline/tester/issue-%d", issue), "main", "test: own", fmt.Sprintf("Refs #%d", issue), true)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Comment(forge.Target{Kind: "merge-request", ID: id}, fmt.Sprintf(`<!-- workline:tester-record {"issue":%d,"base":"main","files":{%q:"b%d"}} -->`, issue, file, issue), forge.Marker("sticky=tester/"+testmark.DraftRecordKey)); err != nil {
			t.Fatal(err)
		}
	}
	asked := []devmark.Asked{{Key: "tester|old.sh" + letGoKey, Where: "old.sh", Holds: testerHolds, Detail: "base"}}
	a := settled(devmark.Act{Issue: 1, Acceptance: []string{"old.sh"}}, asked)
	_, b, err := roundBounds(l, l, l.Repo, a, 1)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere(l.Repo, "", asked, b)
	kept, taken := takeRewrites(asked, b)
	if len(kept) != 1 || taken["old.sh"] != "base" {
		t.Fatalf("kept %v, taken %v; want it given back", kept, taken)
	}
	check, err := readBounds(l, l, l.Repo, forge.Issue{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if b.Frozen["old.sh"] != 2 || check.Frozen["old.sh"] != 2 {
		t.Errorf("let go, frozen for %d in the round, %d in the bounds check; want 2 in both", b.Frozen["old.sh"], check.Frozen["old.sh"])
	}
	if got := takenAcceptance(a.Acceptance, taken, b); len(got) != 0 {
		t.Errorf("its record still names %v", got)
	}
	// Until a push gives it back, the record written names it still.
	if body := recordBody(a); !strings.Contains(body, `"acceptance":["old.sh"]`) || strings.Contains(body, "let-go") {
		t.Errorf("the record before it is given back = %s", body)
	}
	task := roundTask(round{Asked: kept}, forge.Issue{ID: 1}, b, Settings{}, "", nil)
	if strings.Contains(task, "yours to change") || !strings.Contains(task, "the tests of #2 still freeze it") {
		t.Errorf("the task does not say old.sh stays frozen for #2:\n%s", task)
	}
}

// A file another issue's Draft freezes is no objection's: a finding on it,
// and an edit of it refused, say whose it is.
func TestFileFrozenForAnotherIssueSaysWhose(t *testing.T) {
	b := Bounds{Issue: 1, Draft: 5, Frozen: map[string]int{"own.sh": 1, "old.sh": 2}}
	c := checker{b: b}
	said := func(file string) string {
		return frozenNote(devmark.Asked{Where: file + ":3"}, b) + "\n" + why(c.refusal(file, "acceptance-test-edit"))
	}
	if got := said("own.sh"); !strings.Contains(got, "object to that test") || !strings.Contains(got, "objects to it") || strings.Contains(got, "#") {
		t.Errorf("its own: %s\nwant it told twice to object", got)
	}
	if got := said("old.sh"); strings.Count(got, "#2") < 2 || strings.Contains(got, "object to that test") || strings.Contains(got, "objects to it") {
		t.Errorf("another issue's: %s\nwant #2 named twice, no objection asked", got)
	}
}
