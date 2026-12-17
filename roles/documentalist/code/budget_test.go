package documentalist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// A task holding one doc judged whole, its sources at the default
// whole-chars, fits the role's context budget at the measured ratio (#235):
// read in one reading, not in parts. A feedback of 5,000 characters is room
// for an answer asked again. A project raising whole-chars past it is not
// refused: such a task is read in parts by the engine.
func TestOneDocTaskFitsTheBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // the role's own facets, none of this machine's
	r, err := role.Load("../../../roles", "documentalist")
	if err != nil {
		t.Fatal(err)
	}
	run := t.TempDir()
	os.MkdirAll(filepath.Join(run, "in"), 0o755)
	os.MkdirAll(filepath.Join(run, "out"), 0o755)
	line := "\tif n, err := f(x[i]); err != nil {\n"
	largest := taskChars(Settings{}) // whole-chars at its default
	os.WriteFile(filepath.Join(run, "in", "task.md"), []byte(strings.Repeat(line, largest/len(line))), 0o644)
	os.WriteFile(filepath.Join(run, "out", "feedback.md"), []byte(strings.Repeat("x", 5000)), 0o644)
	if _, _, err := agent.Prompt(agent.Request{RunDir: run, Repo: t.TempDir(), Role: r}); err != nil {
		t.Errorf("a task holding one doc whole is past the budget: %v", err)
	}
}
