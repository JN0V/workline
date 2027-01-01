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

// A conflict in a frozen test, asked on the tester's Draft: no round is
// due while the tester has not answered; due once its Draft holds main,
// its record naming the file it holds, main merged in with that file,
// though the branch took an earlier rewrite of it by a commit of its own;
// and, the Draft closed with no answer, due as any conflict.
func TestConflictWaitsForTheTestersMerge(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("spec.sh", "one\n")
	write("old.sh", "older\n")
	git("add", ".")
	git("commit", "-q", "-m", "test: one")
	git("checkout", "-q", "-b", "workline/tester/issue-1")
	write("spec.sh", "one\nown\n")
	git("commit", "-q", "-am", "test: own")
	git("branch", "workline/developer/1")
	write("spec.sh", "one\nown\nrewritten\n")
	git("commit", "-q", "-am", "test: rewrite own on an objection")
	from := git("rev-parse", "HEAD")
	git("checkout", "-q", "workline/developer/1")
	write("spec.sh", "one\nown\nrewritten\n")
	write("code.sh", "code\n")
	write("old.sh", "older\nonce the tester's\n")
	git("add", ".")
	git("commit", "-q", "-m", "fix: code")
	head := git("rev-parse", "HEAD")
	git("checkout", "-q", "main")
	write("spec.sh", "one\nmain\n")
	git("commit", "-q", "-am", "test: main")
	main := git("rev-parse", "HEAD")

	l := &forge.Local{Repo: repo}
	if _, err := l.Open("an issue", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	draft, err := l.OpenMergeRequest("workline/tester/issue-1", "main", "test: own", "Refs #1", true)
	if err != nil {
		t.Fatal(err)
	}
	record := func() {
		t.Helper()
		body := fmt.Sprintf(`<!-- workline:tester-record {"issue":1,"base":%q,"files":{"spec.sh":%q}} -->`, main, git("rev-parse", "workline/tester/issue-1:spec.sh"))
		if err := l.Sticky(forge.Target{Kind: "merge-request", ID: draft}, body, forge.Marker("sticky=tester/"+testmark.DraftRecordKey), true); err != nil {
			t.Fatal(err)
		}
	}
	record()
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "fix: code", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	mr, err := l.MergeRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	a := devmark.Act{Act: "code", Issue: 1, From: from, Acceptance: []string{"spec.sh"}, Widen: &devmark.Widen{At: head, Objected: true, Draft: draft, Merge: main}}
	if base, due := conflictNow(l, forge.Kept{}, a, repo, mr, head); due {
		t.Errorf("due on %s before the tester's answer", base)
	}
	git("checkout", "-q", "workline/tester/issue-1")
	_ = exec.Command("git", "-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "merge", "-q", "main").Run() // in conflict
	write("spec.sh", "one\nmain\nown\nrewritten\n")
	git("add", ".")
	git("commit", "-q", "-m", "Merge branch 'main'")
	tip := git("rev-parse", "HEAD")
	if base, due := conflictNow(l, forge.Kept{}, a, repo, mr, head); due {
		t.Errorf("due on %s, the Draft's record not naming the file it holds", base)
	}
	record()
	if base, due := conflictNow(l, forge.Kept{}, a, repo, mr, head); !due || base != main {
		t.Errorf("once the Draft holds main: %q, %v; want %s due", base, due, main)
	}
	r := round{Record: a, At: head, Merge: main}
	tree, files, err := mergeIn(l, repo, mr, &r)
	if err != nil || len(files) > 0 || r.Merge != main || r.From != tip {
		t.Fatalf("mergeIn: in conflict %v, merges %s from %s, %v; want main as the Draft holds it", files, r.Merge, r.From, err)
	}
	if got := git("show", tree+":spec.sh"); got != "one\nmain\nown\nrewritten" {
		t.Errorf("the frozen file merged in = %q, want both sides", got)
	}
	if got := git("show", tree+":old.sh"); got != "older\nonce the tester's" {
		t.Errorf("a file not let go merged in = %q, want it as the branch holds it", got)
	}
	let := round{Record: settled(devmark.Act{Act: "code", Issue: 1, From: from, Acceptance: []string{"old.sh", "spec.sh"}}, []devmark.Asked{{Key: "tester|old.sh" + letGoKey, Where: "old.sh", Holds: testerHolds}}), At: head, Merge: main}
	if tree, _, err := mergeIn(l, repo, mr, &let); err != nil || git("show", tree+":old.sh") != "older" || git("show", tree+":spec.sh") != "one\nmain\nown\nrewritten" {
		t.Errorf("a file let go, merged as the Draft holds main: %v; want it as main has it, the frozen one as the Draft has it", err)
	}
	if done := let.took(let.Record); !slices.Equal(done.Acceptance, []string{"spec.sh"}) || len(done.LetGo) != 0 {
		t.Errorf("its record once merged: frozen %v, let go %v; want spec.sh alone", done.Acceptance, done.LetGo)
	}
	if done := r.took(a); done.At != main || done.From != tip || done.Widen.Objected || !a.Widen.Objected {
		t.Errorf("the record once merged = %+v, %+v", done, done.Widen)
	}

	// Closed with no answer: nobody settles it there, today's round does.
	git("checkout", "-q", "main")
	git("branch", "-q", "-f", "workline/tester/issue-1", from)
	if err := l.CloseMergeRequest("workline/tester/issue-1", "closed", "closed"); err != nil {
		t.Fatal(err)
	}
	if base, due := conflictNow(l, forge.Kept{}, a, repo, mr, head); !due || base != main {
		t.Errorf("the Draft closed: %q, %v; want %s due", base, due, main)
	}
}
