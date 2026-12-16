package runner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// noteAnswerer answers every call with one note, spending 5000 tokens,
// and keeps what each call was asked as.
type noteAnswerer struct{ asked []string }

func (a *noteAnswerer) Propose(req agent.Request) (agent.Call, error) {
	a.asked = append(a.asked, filepath.Base(req.RunDir)+" "+req.Role.InstructionFacet+" "+strings.Join(req.Role.Intentions, ",")+" "+req.Role.Model.Tier)
	call := agent.Call{Agent: "fake", TokensIn: 5000}
	return call, os.WriteFile(filepath.Join(req.RunDir, "out", "intentions.yaml"), []byte("- note: |\n    no blocking defect\n"), 0o644)
}

// A part of one of the role's tasks
// Given a role whose task `verify` answers notes on the frontier tier,
// its question in two parts each marked as that task, beside a lens's
// part, and a run whose ai-max-tokens the first call passes,
// When the engine asks the parts,
// Then each part of the task is asked as the task is, its instruction,
// intentions and tier, and answers a note; the second is asked though the
// cap is passed, so the task is never left half read; the lens's part,
// asked after, is refused for the tokens spent, as before.
func TestPartOfATaskAskedAsTheTaskWhole(t *testing.T) {
	runDir := t.TempDir()
	var tasks []string
	for _, name := range []string{"reader-1", "reader-2", "z-lens"} {
		dir := filepath.Join(runDir, "in", "parts", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "task.md"), []byte("Review this part.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if name != "z-lens" {
			if err := os.WriteFile(filepath.Join(dir, "task-kind"), []byte("verify\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		tasks = append(tasks, filepath.Join(dir, "task.md"))
	}
	if err := os.MkdirAll(filepath.Join(runDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &role.Role{Name: "reviewer", PartIntentions: []string{"finding"}, Intentions: []string{"comment", "note"},
		Model: role.Model{Tier: "standard", Tasks: map[string]role.Model{"verify": {Tier: "frontier", Instruction: "tasks/verify.md", Intentions: []string{"note"}}}}}
	ag := &noteAnswerer{}
	res := &Result{maxTokens: 1000}
	if err := askParts(r, Options{}, ag, runDir, tasks, res); err != nil {
		t.Fatal(err)
	}
	if want := []string{"reader-1 tasks/verify.md note frontier", "reader-2 tasks/verify.md note frontier"}; !slices.Equal(ag.asked, want) {
		t.Errorf("asked %q, want %q", ag.asked, want)
	}
	for _, name := range []string{"reader-1", "reader-2"} {
		if data, err := os.ReadFile(filepath.Join(runDir, "in", "parts", name, "answer.yaml")); err != nil || !strings.Contains(string(data), "note:") {
			t.Errorf("%s: answer %q (%v), want its note", name, data, err)
		}
	}
	if why, err := os.ReadFile(filepath.Join(runDir, "in", "parts", "z-lens", "unanswered")); err != nil || !strings.HasPrefix(string(why), "spent:") {
		t.Errorf("the lens's part: unanswered %q (%v), want it refused for the tokens spent", why, err)
	}
	if res.maxTokens != 1000 {
		t.Errorf("the run's ai-max-tokens is %d after the parts, want 1000 kept", res.maxTokens)
	}
}
