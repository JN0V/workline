package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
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

// partsOf writes a question in parts, each a part of the task verify
// but the last, z-lens, a lens's.
func partsOf(t *testing.T, runDir string, names ...string) []string {
	t.Helper()
	var tasks []string
	for _, name := range names {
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
	return tasks
}

// partReader answers a part with a note, after slow on reader-1; a part
// named in down fails, its provider out of reach. It keeps each call's
// part and the time it was given.
type partReader struct {
	slow  time.Duration
	down  []string
	asked []string
}

func (a *partReader) Propose(req agent.Request) (agent.Call, error) {
	name := filepath.Base(req.RunDir)
	a.asked = append(a.asked, name+" "+req.Role.Model.Timeout)
	if slices.Contains(a.down, name) {
		return agent.Call{Agent: "fake"}, fmt.Errorf("%w: the provider is out of reach", agent.ErrUnavailable)
	}
	if name == "reader-1" {
		time.Sleep(a.slow)
	}
	return agent.Call{Agent: "fake"}, os.WriteFile(filepath.Join(req.RunDir, "out", "intentions.yaml"), []byte("- note: |\n    no blocking defect\n"), 0o644)
}

// readerRole is a role whose task verify answers notes, within 20 minutes.
func readerRole() *role.Role {
	return &role.Role{Name: "reviewer", PartIntentions: []string{"finding"}, Intentions: []string{"comment", "note"},
		Model: role.Model{Tier: "standard", Tasks: map[string]role.Model{"verify": {Tier: "frontier", Timeout: "20m", Instruction: "tasks/verify.md", Intentions: []string{"note"}}}}}
}

// A task begun past the run's wait
// Given a role's task in three parts, beside a lens's part, and a run
// whose ai-max-seconds the first part's call passes,
// When the engine asks the parts,
// Then the first part, asked while the run may still wait, is begun
// within its own model.timeout, never cut at what the run has left; the
// second and third are asked all the same, each within its own
// model.timeout, so the task is never left half read; their time is the
// run's; the lens's part, after, is refused for the time spent.
func TestPartsOfATaskBegunPastTheWait(t *testing.T) {
	runDir := t.TempDir()
	tasks := partsOf(t, runDir, "reader-1", "reader-2", "reader-3", "z-lens")
	ag := &partReader{slow: 150 * time.Millisecond}
	res := &Result{maxSeconds: 1, waited: 900 * time.Millisecond}
	if err := askParts(readerRole(), Options{}, ag, runDir, tasks, res); err != nil {
		t.Fatal(err)
	}
	if want := []string{"reader-1 20m", "reader-2 20m", "reader-3 20m"}; !slices.Equal(ag.asked, want) {
		t.Errorf("asked %q: want %q, each part within its own 20m", ag.asked, want)
	}
	for _, name := range []string{"reader-1", "reader-2", "reader-3"} {
		if _, err := os.Stat(filepath.Join(runDir, "in", "parts", name, "answer.yaml")); err != nil {
			t.Errorf("%s: %v, want its answer", name, err)
		}
	}
	if why, err := os.ReadFile(filepath.Join(runDir, "in", "parts", "z-lens", "unanswered")); err != nil || !strings.HasPrefix(string(why), "spent:") {
		t.Errorf("the lens's part: unanswered %q (%v), want it refused for the time spent", why, err)
	}
	if res.maxSeconds != 1 || res.waited < time.Second {
		t.Errorf("ai-max-seconds %d, waited %s: want 1 kept, the parts' time counted", res.maxSeconds, res.waited)
	}
}

// A task not begun past a cap
// Given a role's task in two parts, and a run that has already spent its
// ai-max-tokens, or waited its ai-max-seconds,
// When the engine asks the parts,
// Then no part is asked: the first is refused for what was spent, the
// second not asked; the reading is not begun, never begun and cut.
func TestPartsOfATaskNotBegunPastACap(t *testing.T) {
	for _, c := range []struct {
		cap string
		res *Result
	}{
		{"tokens", &Result{maxTokens: 1000, Calls: []agent.Call{{TokensIn: 5000}}}},
		{"seconds", &Result{maxSeconds: 1, waited: time.Second}},
	} {
		runDir := t.TempDir()
		tasks := partsOf(t, runDir, "reader-1", "reader-2")
		ag := &partReader{}
		if err := askParts(readerRole(), Options{}, ag, runDir, tasks, c.res); err != nil {
			t.Fatal(err)
		}
		if len(ag.asked) != 0 {
			t.Errorf("%s spent: asked %q, want no part asked", c.cap, ag.asked)
		}
		for name, want := range map[string]string{"reader-1": "spent: ", "reader-2": "not asked: "} {
			if why, err := os.ReadFile(filepath.Join(runDir, "in", "parts", name, "unanswered")); err != nil || !strings.Contains(string(why), want) {
				t.Errorf("%s spent: %s unanswered %q (%v), want %q", c.cap, name, why, err, want)
			}
		}
	}
}

// A part out of reach
// Given a role's task in four parts, its agent out of reach for one part,
// When the engine asks the parts,
// Then that part is said unanswered, and the others are asked and answer;
// out of reach for two parts in a row, the parts after them are not asked.
func TestPartOutOfReachAsksTheNext(t *testing.T) {
	t.Setenv("WORKLINE_RETRY_PAUSE", "0")
	for _, c := range []struct {
		down     []string
		asked    int
		answered []string
		notAsked []string
	}{
		{[]string{"reader-2"}, 4, []string{"reader-1", "reader-3", "reader-4"}, nil},
		{[]string{"reader-2", "reader-3"}, 3, []string{"reader-1"}, []string{"reader-4"}},
		{[]string{"reader-1", "reader-3"}, 4, []string{"reader-2", "reader-4"}, nil},
	} {
		runDir := t.TempDir()
		tasks := partsOf(t, runDir, "reader-1", "reader-2", "reader-3", "reader-4")
		ag := &partReader{down: c.down}
		if err := askParts(readerRole(), Options{}, ag, runDir, tasks, &Result{}); err != nil {
			t.Fatal(err)
		}
		if len(ag.asked) != c.asked {
			t.Errorf("down %q: asked %q, want %d calls", c.down, ag.asked, c.asked)
		}
		for _, name := range c.answered {
			if _, err := os.Stat(filepath.Join(runDir, "in", "parts", name, "answer.yaml")); err != nil {
				t.Errorf("down %q: %s %v, want its answer", c.down, name, err)
			}
		}
		for _, name := range c.down {
			if why, err := os.ReadFile(filepath.Join(runDir, "in", "parts", name, "unanswered")); err != nil || !strings.HasPrefix(string(why), "unavailable: ") || strings.Contains(string(why), "not asked") {
				t.Errorf("down %q: %s unanswered %q (%v), want it asked and out of reach", c.down, name, why, err)
			}
		}
		for _, name := range c.notAsked {
			if why, err := os.ReadFile(filepath.Join(runDir, "in", "parts", name, "unanswered")); err != nil || !strings.Contains(string(why), "not asked: ") {
				t.Errorf("down %q: %s unanswered %q (%v), want it not asked", c.down, name, why, err)
			}
		}
	}
}

// proseAfter answers each part with a note, prose after it, and fails as
// an agent whose answer is no YAML list does.
type proseAfter struct{ calls int }

func (a *proseAfter) Propose(req agent.Request) (agent.Call, error) {
	a.calls++
	call := agent.Call{Agent: "fake"}
	answer := "- note: |\n    no blocking defect\n\nI read the other parts' files too.\n"
	if err := os.WriteFile(filepath.Join(req.RunDir, "out", "agent-answer.txt"), []byte(answer), 0o644); err != nil {
		return call, err
	}
	return call, &unreadError{"yaml: line 4: could not find expected ':'"}
}

// Prose after a part's note
// Given a role's task in two parts, each answered with its note and a
// sentence after it,
// When the engine asks the parts,
// Then each part's note is its answer, read at once, never asked again;
// the prose skipped is said, answer-mended, where the part is.
func TestPartProseAfterItsNoteSkipped(t *testing.T) {
	runDir := t.TempDir()
	tasks := partsOf(t, runDir, "reader-1", "reader-2")
	r := readerRole()
	r.Model.PromoteAfter = 1
	verify := r.Model.Tasks["verify"]
	verify.PromoteAfter = 1
	r.Model.Tasks["verify"] = verify
	ag := &proseAfter{}
	res := &Result{}
	if err := askParts(r, Options{}, ag, runDir, tasks, res); err != nil {
		t.Fatal(err)
	}
	if ag.calls != 2 {
		t.Errorf("%d calls, want 2: no part asked again", ag.calls)
	}
	for _, name := range []string{"reader-1", "reader-2"} {
		if data, err := os.ReadFile(filepath.Join(runDir, "in", "parts", name, "answer.yaml")); err != nil || !strings.Contains(string(data), "no blocking defect") || strings.Contains(string(data), "other parts") {
			t.Errorf("%s: answer %q (%v), want its note alone", name, data, err)
		}
		if !slices.ContainsFunc(res.Findings, func(f verdict.Finding) bool {
			return f.Rule == "answer-mended" && f.Where == name && strings.HasPrefix(f.Message, "prose after the list, 1 line(s), skipped: ")
		}) {
			t.Errorf("%s: findings %+v, want the prose skipped said", name, res.Findings)
		}
	}
	if slices.ContainsFunc(res.Findings, func(f verdict.Finding) bool { return f.Rule == "part-asked-again" }) {
		t.Errorf("findings %+v: no part asked again", res.Findings)
	}
}
