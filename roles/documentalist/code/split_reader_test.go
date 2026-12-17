package documentalist

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// New page among user pages:
// Given a split patch whose new page sits among user pages and has a
// paragraph over the budget,
// When the judge checks it,
// Then the patch is kept, `paragraph-too-long` and the page said: a size is
// weighed, never refused on its own.
func TestNewPageAmongUserPages(t *testing.T) {
	repo := t.TempDir()
	long := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty."
	doc := "# A\n\nIntro.\n\n## Moved\n\n" + long + "\n"
	for p, c := range map[string]string{"docs/dev/a.md": doc} {
		full := filepath.Join(repo, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", repo, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	diff := "diff --git a/docs/dev/a.md b/docs/dev/a.md\n" +
		"--- a/docs/dev/a.md\n+++ b/docs/dev/a.md\n" +
		"@@ -5,3 +5,1 @@\n" +
		"-## Moved\n-\n-" + long + "\n" +
		"+See [moved](../user/moved.md).\n" +
		"diff --git a/docs/user/moved.md b/docs/user/moved.md\n" +
		"new file mode 100644\n" +
		"--- /dev/null\n+++ b/docs/user/moved.md\n" +
		"@@ -0,0 +1,3 @@\n" +
		"+## Moved\n+\n+" + long + "\n"
	s := Settings{
		Docs: []string{"docs/**"},
		Reader: Reader{
			Pages:          []string{"docs/user/**"},
			ParagraphWords: 10,
			CellWords:      10,
		},
	}
	c := &splitTask{Doc: "docs/dev/a.md", Keys: []string{"doc-too-long docs/dev/a.md"}}
	refused, w, _, err := judgeSplit(repo, s, c, splitOf(diff), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range refused {
		if strings.Contains(f.Message, "paragraph-too-long") {
			t.Fatalf("a size crossed refuses nothing, got %+v", f)
		}
	}
	named := false
	for _, f := range w.said {
		if strings.Contains(f.Rule+" "+f.Message, "paragraph-too-long") && strings.Contains(f.Where, "docs/user/moved.md") {
			named = true
		}
	}
	if !named {
		t.Fatalf("want a warning naming paragraph-too-long and docs/user/moved.md, got %+v", w.said)
	}
}

// Pointer budget off:
// Given a project that sets budgets.pointer-words to null (0, off),
// When the split task is written,
// Then it says no length for a pointer, nor a judge on a longer one;
// and on, it says the budget and the judge.
func TestSplitTaskSaysNoPointerLengthOff(t *testing.T) {
	c := &splitTask{Doc: "docs/a.md"}
	tree := Tree{Docs: map[string]string{"docs/a.md": "# A\n"}}
	off := writeSplitTask(c, nil, tree, Budgets{PageWords: 80})
	if strings.Contains(off, "about 0 words") || strings.Contains(off, "put to a judge") || !strings.Contains(off, "table\nrow linking to the page") {
		t.Errorf("budget off, the task says a pointer's length:\n%s", off)
	}
	on := writeSplitTask(c, nil, tree, Budgets{PageWords: 80, PointerWords: 30})
	if !strings.Contains(on, "row of about 30 words linking") || !strings.Contains(on, "a longer one is put to a judge") {
		t.Errorf("budget on, the task does not say it:\n%s", on)
	}
}
