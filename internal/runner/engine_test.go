package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAskAgain(t *testing.T) {
	for _, c := range []struct {
		promoteAfter int
		want         string // tier of each attempt after the first, until it stops
	}{
		{0, ""},
		{1, "standard"},
		{2, "light standard"},
		{3, "light light standard"},
	} {
		got, tier := "", "light"
		for failures := 1; ; failures++ {
			retry, next := askAgain(failures, c.promoteAfter, tier)
			if !retry {
				break
			}
			tier = next
			got += " " + tier
		}
		if got != " "+c.want && !(c.want == "" && got == "") {
			t.Errorf("promote-after %d: attempts after the first on %q, want %q", c.promoteAfter, got, c.want)
		}
	}
}

// An answer broken in one claim is read claim by claim; a claim holding
// code pasted with its tabs, or a text cut by ` #`, is mended as the whole
// answer would be (agent.Mend), never counted as unreadable.
func TestClaimsOneByOneMended(t *testing.T) {
	answer := "- claim:\n    quote: |\n\tif ok {\n    why: covered by #20 too\n" +
		"- claim: {quote: \"a\"\n" +
		"- claim:\n    quote: |\n        x\n}\n" + // a line at the start of the line: the item broken, not cut
		"- claim:\n    why: see #3 below\n```\nThat is all.\n"
	read, broken, mended := claimsOneByOne(answer)
	if read != 2 || len(broken) != 2 || len(mended) != 2 || mended[1][0] != '2' {
		t.Fatalf("read %d, broken %v, mended %q", read, broken, mended)
	}
	claims := claimsRead(answer)
	c := claims[0].Value.(map[string]any)
	if c["quote"] != "\tif ok {\n" || c["why"] != "covered by #20 too" {
		t.Errorf("the claim was not read as written: %q", c)
	}
	if c := claims[1].Value.(map[string]any); c["why"] != "see #3 below" {
		t.Errorf("the claim before the fence was not read as written: %q", c)
	}
	if b := broken[1].Value.(map[string]any)["unreadable"]; b != "- claim:\n    quote: |\n        x\n}" {
		t.Errorf("the broken claim is not kept whole: %q", b)
	}
	// A line saying no count is said as it is.
	if got := mendedTogether([]string{"2 blocks", "a block", "1 text", "1 blocks", "a block"}); len(got) != 3 || got[0] != "3 blocks" || got[1] != "a block" {
		t.Errorf("mended together: %q", got)
	}
}

func TestInPartsSummary(t *testing.T) {
	const how = "its task read in 3 parts, past the role's context budget"
	if got := inPartsSummary("", 3); got != how {
		t.Errorf("empty: got %q", got)
	}
	if got := inPartsSummary("docs to check", 3); got != "docs to check ("+how+")" {
		t.Errorf("said: got %q", got)
	}
}

// A task is cut on line ends, the first part at most its own size, a line
// longer than a part on a rune, never through one; every character kept.
func TestCutInParts(t *testing.T) {
	text := "ab\ncd\nef\n"
	got := cutInParts(text, 3, 6)
	if len(got) != 2 || got[0].text != "ab\n" || got[0].from != 1 || got[0].to != 1 ||
		got[1].text != "cd\nef\n" || got[1].from != 2 || got[1].to != 3 {
		t.Fatalf("cut: %+v", got)
	}
	long := "x\n" + strings.Repeat("é", 5) + "\n"
	parts := cutInParts(long, 2, 4)
	var back strings.Builder
	for _, p := range parts {
		if !utf8.ValidString(p.text) || len(p.text) > 4 {
			t.Errorf("a part through a rune or past its size: %q", p.text)
		}
		back.WriteString(p.text)
	}
	if back.String() != long || parts[len(parts)-1].to != 2 {
		t.Errorf("parts %+v do not make the text back", parts)
	}
	if cutInParts(text, 0, 6) != nil {
		t.Error("a first part that holds nothing gives parts")
	}
}

// A diff in a comment is copied whole and applied: no line of it ends its
// block, and the block holds it as git wrote it, a last blank line of
// context too (#145).
func TestDiffBlock(t *testing.T) {
	plain := "--- a/doc.md\n+++ b/doc.md\n@@ -1,2 +1,2 @@\n Title\n-old\n+new\n"
	if got, want := diffBlock(strings.TrimSuffix(plain, "\n")), "```diff\n"+plain+"```"; got != want {
		t.Errorf("without a backtick, the block changed:\n%s\nwant:\n%s", got, want)
	}
	fenced := "--- a/doc.md\n+++ b/doc.md\n@@ -1,4 +1,5 @@\n ```sh\n tool\n ```\n+```\n \n"
	got := diffBlock(fenced)
	open, rest, _ := strings.Cut(got, "\n")
	fence := strings.TrimSuffix(open, "diff")
	if !strings.HasPrefix(fence, "```") || strings.Trim(fence, "`") != "" {
		t.Fatalf("opens with %q, not a fence and diff", open)
	}
	if inside, ok := strings.CutSuffix(rest, fence); !ok || inside != fenced {
		t.Errorf("the block holds %q, want the diff %q", inside, fenced)
	}
	// CommonMark closes a fence on a line of as many backticks or more,
	// indented three spaces at most.
	for _, l := range strings.Split(fenced, "\n") {
		if bare := strings.TrimLeft(l, " "); len(l)-len(bare) <= 3 && strings.HasPrefix(bare, fence) {
			t.Errorf("line %q of the diff closes the block's fence %q", l, fence)
		}
	}
}

// The diff a comment shows applies whole with `git apply`: a doc changed,
// its hunk ending on a blank line of context, and docs the run created, in
// a folder of their own too; the index is left as it was (#145).
func TestWrittenDiffAppliesWhole(t *testing.T) {
	repo, run, write := gitRepo(t)
	write("doc.md", "# Doc\n\nOne.\nTwo.\nThree.\n\nFour.\n")
	run("add", "doc.md")
	run("commit", "-qm", "docs: start")
	want := map[string]string{
		"doc.md":     "# Doc\n\nOne, changed.\nTwo.\nThree.\n\nFour.\n",
		"new.md":     "# New\n\nSplit off.\n",
		"cards/c.md": "# Card\n",
		"empty.md":   "",
	}
	if err := os.Mkdir(filepath.Join(repo, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, s := range want {
		write(p, s)
	}
	status := run("status", "--porcelain")
	if diff, err := writtenDiff(runState{Repo: repo}); err != nil || diff != "" {
		t.Errorf("nothing written: diff %q, %v; want none, not the whole tree's", diff, err)
	}
	diff, err := writtenDiff(runState{Repo: repo, Written: []string{"doc.md", "new.md", "cards/c.md", "empty.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if now := run("status", "--porcelain"); now != status {
		t.Errorf("the index changed: %q, was %q", now, status)
	}
	run("checkout", "--", "doc.md")
	for _, p := range []string{"new.md", "cards", "empty.md"} {
		if err := os.RemoveAll(filepath.Join(repo, p)); err != nil {
			t.Fatal(err)
		}
	}
	write("comment.patch", diff)
	run("apply", "comment.patch")
	for p, s := range want {
		if got, err := os.ReadFile(filepath.Join(repo, p)); err != nil || string(got) != s {
			t.Errorf("%s after git apply: %q (%v), want %q", p, got, err, s)
		}
	}
}

// An executable's text edited is text: its index line names its mode,
// unchanged, and so is a new script made executable; a mode changed, a
// link, a submodule, an executable deleted are not (#1330, A5 of the
// developer's audit).
func TestNotText(t *testing.T) {
	hunk := "--- a/bin/run\n+++ b/bin/run\n@@ -1 +1 @@\n-a\n+b\n"
	for head, refused := range map[string]bool{
		"index 7898192..6178079 100644":                 false,
		"index 7898192..6178079 100755":                 false,
		"index 7898192..6178079":                        false,
		"index 7898192..6178079 120000":                 true,
		"index 7898192..6178079 160000":                 true,
		"old mode 100644\nnew mode 100755":              true,
		"old mode 100755\nnew mode 100644":              true,
		"new file mode 100755\nindex 0000000..6178079":  false,
		"new file mode 120000\nindex 0000000..6178079":  true,
		"deleted file mode 100755\nindex 7898192..0000": true,
	} {
		if why := notText("diff --git a/bin/run b/bin/run\n" + head + "\n" + hunk); (why != "") != refused {
			t.Errorf("%q: notText = %q, want refused %v", head, why, refused)
		}
	}
}

// A patch to an executable keeps its mode, and a text file's index line
// naming 100755 makes no executable: on disk with core.fileMode, in
// what is committed either way (#1330).
func TestPatchKeepsTheMode(t *testing.T) {
	repo, run, write := gitRepo(t)
	run("config", "core.fileMode", "true")
	write("run.sh", "a\n")
	write("doc.md", "a\n")
	run("update-index", "--add", "--chmod=+x", "run.sh")
	run("add", "doc.md")
	run("commit", "-qm", "chore: start")
	if err := os.Chmod(filepath.Join(repo, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &applier{repo: repo, writes: []string{"**"}}
	for file, mode := range map[string]string{"run.sh": "100755", "doc.md": "100755"} {
		diff := "diff --git a/" + file + " b/" + file + "\nindex 7898192..6178079 " + mode +
			"\n--- a/" + file + "\n+++ b/" + file + "\n@@ -1 +1 @@\n-a\n+b\n"
		if err := a.patch(diff); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	for file, want := range map[string]os.FileMode{"run.sh": 0o100, "doc.md": 0} {
		st, err := os.Stat(filepath.Join(repo, file))
		if err != nil {
			t.Fatal(err)
		}
		if got := st.Mode() & 0o100; got != want {
			t.Errorf("%s: its owner's executable bit %o, want %o", file, got, want)
		}
		if b, _ := os.ReadFile(filepath.Join(repo, file)); string(b) != "b\n" {
			t.Errorf("%s holds %q, want the patch's text", file, b)
		}
	}
	run("add", "run.sh", "doc.md")
	if got := run("ls-files", "-s", "run.sh", "doc.md"); !strings.HasPrefix(got, "100644 ") ||
		!strings.Contains(got, "\n100755 ") {
		t.Errorf("the modes staged: %q, want doc.md 100644, run.sh 100755", got)
	}
}

// A new script made executable lands executable, staged 100755 (A5 of
// the developer's audit).
func TestPatchMakesANewScriptExecutable(t *testing.T) {
	repo, run, write := gitRepo(t)
	run("config", "core.fileMode", "true")
	write("doc.md", "a\n")
	run("add", "doc.md")
	run("commit", "-qm", "chore: start")
	a := &applier{repo: repo, writes: []string{"**"}}
	diff := "diff --git a/bin/new.sh b/bin/new.sh\nnew file mode 100755\nindex 0000000..6178079\n--- /dev/null\n+++ b/bin/new.sh\n@@ -0,0 +1 @@\n+echo hi\n"
	if err := a.patch(diff); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(repo, "bin/new.sh")); err != nil || st.Mode()&0o100 == 0 {
		t.Fatalf("bin/new.sh not executable: %v %v", st, err)
	}
	run("add", "bin/new.sh")
	if got := run("ls-files", "-s", "bin/new.sh"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("staged %q, want 100755", got)
	}
}

// A judge's question pre asks again (ADR-0045) is one answered before pre
// ran whose answer pre took away; past the rounds, it is answered as not
// asked, so pre settles it.
func TestJudgeAskedAgain(t *testing.T) {
	run := t.TempDir()
	for key, answered := range map[string]bool{"01": true, "02": true, "03": false} {
		dir := filepath.Join(run, "in", "judge", key)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "question.yaml"), []byte("{question: q}"), 0o644)
		if answered {
			os.WriteFile(filepath.Join(dir, "answer.yaml"), []byte("yes: true"), 0o644)
		}
	}
	before := judgeAnswered(run)
	if len(before) != 2 {
		t.Fatalf("answered: %v", before)
	}
	os.Remove(filepath.Join(run, "in", "judge", "02", "answer.yaml")) // pre asks 02 again
	again := askedAgain(run, before)
	if len(again) != 1 || !strings.HasSuffix(again[0], filepath.Join("02", "question.yaml")) {
		t.Errorf("asked again: %v; want 02 alone, never 03, which was never answered", again)
	}
	if err := notAsked(again, "not asked: past 10 rounds of the judge"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(run, "in", "judge", "02", "answer.yaml")); !strings.Contains(string(data), "error: 'not asked: past 10 rounds of the judge'") {
		t.Errorf("past the rounds, answered as not asked: %s", data)
	}
	if len(askedAgain(run, judgeAnswered(run))) != 0 {
		t.Error("once answered, nothing is asked again")
	}
}

// A note is said as a person reads it: a documentalist's {doc, text} with
// its docs before its words (#449), any other value as it reads.
func TestNoteText(t *testing.T) {
	for _, c := range []struct {
		note any
		want string
	}{
		{"  a message for a person \n", "a message for a person"},
		{map[string]any{"doc": "docs/a.md", "text": "Kept, not confirmed."}, "docs/a.md: Kept, not confirmed."},
		{map[string]any{"doc": []any{"docs/a.md", "docs/b.md"}, "text": "Kept."}, "docs/a.md, docs/b.md: Kept."},
		{map[string]any{"text": "No doc named."}, "No doc named."},
		{map[string]any{"doc": "docs/a.md", "text": 33}, "docs/a.md: 33"},
		{map[string]any{"doc": "docs/a.md", "text": ""}, "docs/a.md:"},
		{map[string]any{"doc": "docs/a.md", "text": nil}, "docs/a.md:"},
	} {
		if got := noteText(c.note); got != c.want {
			t.Errorf("noteText(%v) = %q, want %q", c.note, got, c.want)
		}
	}
}
