package developer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/agent"
	"github.com/JN0V/workline/internal/kit/devmark"
)

// TestMeasureOnThePullRequest: a change to the line's mechanics names the
// measure it should move, read from its agent's file, taken out of its
// worktree, and put on its pull request's body (#2530).
func TestMeasureOnThePullRequest(t *testing.T) {
	run := t.TempDir()
	tree := filepath.Join(run, agent.WorktreeDir)
	for _, d := range []string{filepath.Join(tree, ".workline"), filepath.Join(run, "out")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(tree, filepath.FromSlash(MeasureFile))
	if err := os.WriteFile(file, []byte("runs a day: 2535,\n down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, unread, err := agentWords(run); err != nil || len(unread) != 0 {
		t.Fatalf("read: %v, %q", err, unread)
	}
	if _, err := os.Lstat(file); err == nil {
		t.Errorf("the measure's file left in the worktree, so in its diff")
	}
	a := devmark.Act{Issue: 3, Measure: measureRead(run)}
	b := body(a, true)
	if !strings.Contains(b, "\n## Measure\n") || !strings.Contains(b, "- runs a day: 2535, down\n") || strings.Contains(b, "none of the five") {
		t.Errorf("body: %s", b)
	}
	if strings.Index(b, "## Measure") > strings.Index(b, "## Verification") {
		t.Errorf("the measure under the Verification: %s", b)
	}
}

// TestMeasureNoneOfTheFive: the list is closed: a measure that is none of
// the five is said so on the pull request; none named, no section.
func TestMeasureNoneOfTheFive(t *testing.T) {
	b := body(devmark.Act{Issue: 3, Measure: "merge time: 4h, down"}, true)
	if !strings.Contains(b, "## Measure") || !strings.Contains(b, "none of the five") || !strings.Contains(b, "merge time: 4h, down") {
		t.Errorf("another measure: %s", b)
	}
	for _, m := range Measures {
		if got := measureNamed("`" + strings.ToUpper(m[:1]) + m[1:] + "`: 3, up"); got != m {
			t.Errorf("%q read as %q", m, got)
		}
	}
	if b := body(devmark.Act{Issue: 3}, true); strings.Contains(b, "## Measure") {
		t.Errorf("no measure, a section: %s", b)
	}
	if b := body(devmark.Act{Issue: 3, Measure: "## rounds: 2, down @someone"}, true); strings.Contains(b, "\n## rounds") {
		t.Errorf("its agent's words forge a heading: %s", b)
	}
}

// TestTaskAsksTheMeasure: the developer's task says what the line's
// mechanics are, the five measures, and where to name one (#2530).
func TestTaskAsksTheMeasure(t *testing.T) {
	task := measureTask()
	for _, w := range append([]string{"mechanics", "routing", "direction", MeasureFile, "never another"}, Measures...) {
		if !strings.Contains(task, w) {
			t.Errorf("the task does not hold %q: %s", w, task)
		}
	}
}
