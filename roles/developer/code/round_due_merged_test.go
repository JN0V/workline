package developer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
)

// A block kept across a merge of main: given the reviewer's block on the
// developer's head, when the developer merges main in, clean, nothing
// else changed, then a round is due on it, as the merge still counts it,
// whoever calls RoundDue (#3258).
func TestRoundDueOnABlockPastACleanMergeOfMain(t *testing.T) {
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(v, "")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "core.hooksPath=/dev/null", "-c", "user.name=T", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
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
	run("init", "-q", "-b", "main")
	write("lib.sh", "add() { :; }\n")
	run("add", "lib.sh")
	run("commit", "-q", "-m", "feat: add")
	run("checkout", "-q", "-b", "workline/developer/1")
	write("lib.sh", "add() { :; }\nmul() { :; }\n")
	run("commit", "-q", "-am", "feat: mul", "-m", "Workline-Role: developer")
	reviewed := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")
	write("NOTES", "notes\n")
	run("add", "NOTES")
	run("commit", "-q", "-m", "docs: notes")
	run("checkout", "-q", "workline/developer/1")
	run("merge", "-q", "--no-edit", "main", "-m", "Merge branch 'main' into workline/developer/1", "-m", "Workline-Role: developer")

	l := &forge.Local{Repo: repo}
	if _, err := l.Open("an issue", "A bug.", []string{"bug"}); err != nil {
		t.Fatal(err)
	}
	id, err := l.OpenMergeRequest("workline/developer/1", "main", "feat: mul", "Closes #1", false)
	if err != nil {
		t.Fatal(err)
	}
	on := forge.Target{Kind: "merge-request", ID: id}
	if err := l.Comment(on, "**The developer's record**\n\n"+devmark.Act{Act: "code", Issue: 1}.Line(), forge.Marker("sticky=developer/"+devmark.RecordKey)); err != nil {
		t.Fatal(err)
	}
	summary := "**workline reviewer**\n\n" +
		`<!-- workline:findings [{"lens":"correctness","holds":"blocks","where":"lib.sh:2","severity":"Important","text":"mul does nothing."}] -->` + "\n" +
		"<!-- workline:at head=" + reviewed + " -->\n<!-- workline:record reviewed=" + reviewed + " runs=1 -->"
	if err := l.Comment(on, summary, forge.Marker("sticky=reviewer/summary")); err != nil {
		t.Fatal(err)
	}
	mr, err := l.MergeRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	due, err := RoundDue(l, repo, mr)
	if err != nil || !due {
		t.Errorf("RoundDue = %v, %v; want a round due: the block at %s stands past the clean merge of main", due, err, reviewed[:7])
	}
}
