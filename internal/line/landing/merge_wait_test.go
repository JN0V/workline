package landing

import (
	"os"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/runner"
)

// The wait is said; A blocking finding still holds: given a developer's
// fix whose reviewer's summary holds a finding from a lens that blocks,
// when the merge pass runs, then it waits (nothing accepted, a
// waits-for-a-yes finding), and the pull request carries one comment
// saying why and what the person does, updated in place: a second pass
// posts no second one.
func TestWeighSaysTheWaitOnABlockingFinding(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	repo, run, write := gitRepo(t)
	write("a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "first")
	run("checkout", "-q", "-b", "workline/developer/1")
	write("b.txt", "b\n")
	run("add", "b.txt")
	run("commit", "-q", "-m", "fix: b", "-m", runner.OwnTrailer+": developer")
	run("checkout", "-q", "main")

	l := &forge.Local{Repo: repo}
	if _, err := l.Open("a bug", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "fix: b", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	target := forge.Target{Kind: "merge-request", ID: id}
	devRecord := "**The developer's record**\n\n" + devmark.Act{Act: "code", Issue: 1}.Line()
	if err := l.Comment(target, devRecord, forge.Marker("sticky=developer/"+devmark.RecordKey)); err != nil {
		t.Fatal(err)
	}
	summary := "**workline reviewer** — verdict pass.\n\n" +
		`<!-- workline:findings [{"lens":"correctness","holds":"blocks","where":"b.txt:1","severity":"Important","text":"Wrong result on empty input"}] -->`
	if err := l.Comment(target, summary, forge.Marker("sticky=reviewer/summary")); err != nil {
		t.Fatal(err)
	}

	n := &normal{local: true, app: forge.LocalApp, steers: func(string) string { return "" }, alone: []string{"records", "derived", "docs", "fix"}}
	o := FollowOptions{Repo: repo, Base: "main", Merge: runner.MergeNormal}
	hand := map[string]kept{}
	weighOnce := func() *runner.Result {
		t.Helper()
		mr, err := l.MergeRequest(id)
		if err != nil {
			t.Fatal(err)
		}
		res := &runner.Result{}
		line, err := weigh(l, l, o, true, mr, res, hand, n)
		if err != nil {
			t.Fatal(err)
		}
		if line != nil {
			t.Fatalf("a fix with a blocking finding open was accepted: %+v", line)
		}
		return res
	}
	// said is the comments workline's wait wrote: neither its record nor
	// the reviewer's.
	said := func() []string {
		t.Helper()
		all, err := l.Comments(target)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range all {
			if !strings.Contains(c, "workline:sticky=developer/") && !strings.Contains(c, "workline:sticky=reviewer/") && !strings.Contains(c, "workline:call=") {
				out = append(out, c)
			}
		}
		return out
	}

	res := weighOnce()
	waited := false
	for _, f := range res.Findings {
		if f.Rule == "waits-for-a-yes" {
			waited = true
		}
	}
	if !waited {
		t.Errorf("no waits-for-a-yes finding: %+v", res.Findings)
	}
	first := said()
	if len(first) != 1 {
		t.Fatalf("the pull request carries %d comments of the wait, want one: %q", len(first), first)
	}
	if !strings.Contains(first[0], "Wrong result on empty input") {
		t.Errorf("the comment does not say why (the blocking finding): %q", first[0])
	}
	if !strings.Contains(first[0], record.AcceptedLabel(l)) {
		t.Errorf("the comment does not say what the person does (put the label %s): %q", record.AcceptedLabel(l), first[0])
	}

	weighOnce()
	second := said()
	if len(second) != 1 || second[0] != first[0] {
		t.Errorf("the second pass posted again or rewrote it differently: %q, then %q", first, second)
	}
	// Beside it, one call, posted once, naming the person and the finding (docs/adr/0076-one-state-comment-a-new-one-only-when-a-person-must-act.md, §3: a new comment only when a person must act).
	all, err := l.Comments(target)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, c := range all {
		if strings.Contains(c, "workline:call=merge-waits=findings") {
			calls = append(calls, c)
		}
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "@") || !strings.Contains(calls[0], "Wrong result on empty input") {
		t.Errorf("want one call naming a person and the finding, after two passes: %q", calls)
	}

	// Other findings, after the first were fixed: the wait asks something
	// else, so the person is called again, once.
	summary = "**workline reviewer** — verdict pass.\n\n" +
		`<!-- workline:findings [{"lens":"correctness","holds":"blocks","where":"b.txt:2","severity":"Important","text":"Overflow on large input"}] -->`
	if err := l.Sticky(target, summary, forge.Marker("sticky=reviewer/summary"), true); err != nil {
		t.Fatal(err)
	}
	weighOnce()
	weighOnce()
	all, err = l.Comments(target)
	if err != nil {
		t.Fatal(err)
	}
	calls = nil
	for _, c := range all {
		if strings.Contains(c, "workline:call=merge-waits=findings") {
			calls = append(calls, c)
		}
	}
	if len(calls) != 2 || !strings.Contains(calls[1], "Overflow on large input") {
		t.Errorf("want a second call, once, naming the other finding: %q", calls)
	}
}
