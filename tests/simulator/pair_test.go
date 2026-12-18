package simulator

// A pair test runs one hand-off of the chain through the real engine: the
// simulator's world, a line's config, one issue, and a scripted agent
// whose answers are fixed per test, read from pairs/answers/ through the
// engine's own reader. It ticks the line until the hand-off is reached,
// then asserts what passed between the two roles. A pair red on a real
// bug is skipped naming its open issue, t.Skip("red: #n"), as the seams.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/checks/gate"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/agent"
)

// pair is one pair test's line: its world, its agent, its clock.
type pair struct {
	t     *testing.T
	w     *world
	agent *scripted
	issue int
	at    time.Time
	ticks int
	last  *states.Result
	// verdicts are the line's verdicts kept on the pull requests' heads,
	// by request (review).
	verdicts map[int]landing.HeadVerdict
}

// scripted answers each role's calls with its files, in order. A call
// with no answer left is kept as unexpected and fails the run: a role
// asked more often than the hand-off needs.
type scripted struct {
	answers    map[string][]string // a role's answer files, the next first
	calls      []scriptedCall
	unexpected []string
	errs       []string // the answers the engine's reader refused
	refuse     string   // while set, every call fails with it: the agent's login refused
}

type scriptedCall struct {
	Tick   int
	Role   string
	Answer string // its file, "" when none was left
	Task   string // what it received: its task, a retry's feedback after
}

func (s *scripted) Propose(r agent.Request) (agent.Call, error) {
	task, _ := os.ReadFile(filepath.Join(r.RunDir, "in", "task.md"))
	// What the agent receives: its task, then the feedback of a run
	// asked again in place (received, as the simulator's).
	task = received(r.RunDir, task)
	// PAIR_DUMP=<folder> keeps each task given, as SIM_DUMP does.
	if d := os.Getenv("PAIR_DUMP"); d != "" {
		_ = os.WriteFile(filepath.Join(d, fmt.Sprintf("%d-%s.md", len(s.calls)+1, r.Role.Name)), task, 0o644)
	}
	// The tester's second reader is asked as the tester; its answers
	// are its own (roleOf).
	role := roleOf(r)
	if s.refuse != "" {
		s.calls = append(s.calls, scriptedCall{Tick: tick, Role: role, Task: string(task)})
		return agent.Call{Agent: "fake", Model: "sim"}, fmt.Errorf("%w: %s", agent.ErrUnavailable, s.refuse)
	}
	q := s.answers[role]
	if len(q) == 0 {
		s.calls = append(s.calls, scriptedCall{Tick: tick, Role: role, Task: string(task)})
		s.unexpected = append(s.unexpected, role)
		return agent.Call{Agent: "fake", Model: "sim"}, fmt.Errorf("pair: no answer left for the %s", role)
	}
	file := q[0]
	s.answers[role] = q[1:]
	s.calls = append(s.calls, scriptedCall{Tick: tick, Role: role, Answer: file, Task: string(task)})
	// Its header, the real case it comes from, is the file's, not the
	// answer's; the rest given as a command agent prints it, read by the
	// engine's own reader.
	data, err := os.ReadFile(file)
	if err != nil {
		return agent.Call{}, err
	}
	lines := strings.Split(string(data), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	// An agent that never answers: the call ends on the role's timeout,
	// as the command agent's does, no answer read.
	if strings.TrimSpace(strings.Join(lines, "\n")) == timesOut {
		return agent.Call{Agent: "fake", Model: "sim"}, fmt.Errorf("%w: the command did not answer within 10m0s (the role's model.timeout)", agent.ErrUnavailable)
	}
	given := filepath.Join(r.RunDir, "pair-answer.txt")
	if err := os.WriteFile(given, []byte(fromTask(strings.Join(lines, "\n"), string(task))), 0o644); err != nil {
		return agent.Call{}, err
	}
	reader, err := agent.Parse("cmd:cat " + strconv.Quote(given))
	if err != nil {
		return agent.Call{}, err
	}
	c, err := reader.Propose(r)
	if err != nil {
		s.errs = append(s.errs, fmt.Sprintf("the %s's %s: %v", r.Role.Name, filepath.Base(file), err))
	}
	return c, err
}

// timesOut is an answer file's whole answer when the agent gives none
// before the role's timeout.
const timesOut = "(no answer within the role's timeout)"

// fromTask fills an answer's placeholders with what its task holds, a
// commit a real agent copies from its task: {{checked}}, the commit a
// doc's patch sets `checked` to; {{checked-was}}, the `checked` the
// doc's numbered lines hold.
func fromTask(answer, task string) string {
	for name, re := range map[string]*regexp.Regexp{"checked": setsChecked, "checked-was": holdsChecked} {
		if m := re.FindStringSubmatch(task); m != nil {
			answer = strings.ReplaceAll(answer, "{{"+name+"}}", m[1])
		}
	}
	return answer
}

var (
	setsChecked  = regexp.MustCompile("sets `checked: ([0-9a-f]+)`")
	holdsChecked = regexp.MustCompile(`(?m)^ *\d+ \| checked: (\S+)$`)
)

// roles are the roles asked, in order.
func (s *scripted) roles() []string {
	var out []string
	for _, c := range s.calls {
		out = append(out, c.Role)
	}
	return out
}

// newPair is the simulator's repository on cfg, one issue on the fake
// forge as a person put it on the line, and answers by role: the names
// of files in pairs/answers/.
func newPair(t *testing.T, cfg string, is forge.FakeItem, answers map[string][]string) *pair {
	t.Helper()
	work := t.TempDir()
	hermetic(t, work)
	// Each tick sets the clock (tick); the caller's put back at the end.
	t.Setenv(clock.Fixed, "")
	repo := filepath.Join(work, "repo")
	for _, d := range []string{"repo", "origin.git"} {
		if out, err := exec.Command("cp", "-a", filepath.Join(filepath.Dir(repoTemplate), d), filepath.Join(work, d)).CombinedOutput(); err != nil {
			t.Fatalf("the repository: %v\n%s", err, out)
		}
	}
	if err := gitIn(repo, "remote", "set-url", "origin", filepath.Join(work, "origin.git")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".workline", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"commit", "-q", "--no-verify", "-am", "chore: the pair's line"}, {"push", "-q", "--no-verify", "origin", "main"}} {
		if err := gitIn(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	is.Labels = append(is.Labels, "workline:to-refine")
	is.LabelEvents = []forge.LabelEvent{{Label: "workline:to-refine", Added: true, Writer: true,
		Note: forge.Note{Author: "JN0V", Insider: true, Created: at.Add(-time.Hour).Format(time.RFC3339)}}}
	is.Labeled = map[string]string{"workline:to-refine": at.Add(-time.Hour).Format(time.RFC3339)}
	if is.Comments == nil {
		is.Comments = []forge.FakeComment{}
	}
	data, _ := json.Marshal(forge.FakeState{Issues: []forge.FakeItem{is}})
	f := filepath.Join(work, "forge.json")
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(forge.ReadsLog(f), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	roles, _ := filepath.Abs(filepath.Join("..", "..", "roles"))
	c, err := routing.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	s := &scripted{answers: map[string][]string{}}
	for role, files := range answers {
		for _, name := range files {
			s.answers[role] = append(s.answers[role], answerFile(t, name))
		}
	}
	return &pair{t: t, w: &world{t: t, repo: repo, forge: f, roles: roles, cfg: c}, agent: s, issue: is.ID, at: at}
}

// answerFile is the path of the answer file name in pairs/answers/.
func answerFile(t *testing.T, name string) string {
	t.Helper()
	p, _ := filepath.Abs(filepath.Join("pairs", "answers", name))
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// tick is one reconcile, the clock 8 h on after it, as the simulator's.
func (p *pair) tick() {
	p.ticks++
	// tick is the package's, read by the agents' calls (agent_test.go);
	// every test that ticks sets it, none reads another's.
	tick = p.ticks
	// The clock, for the engine and the role scripts alike: newPair's
	// t.Setenv puts the caller's value back at the end and forbids a
	// parallel run; it stays at the last tick's between ticks.
	_ = os.Setenv(clock.Fixed, p.at.Format(time.RFC3339))
	defer agent.Hook("pair", p.agent)()
	defer agent.Forget() // the beat over, a login refused in it is forgotten
	before := p.w.mustRead()
	p.last = states.RunWith(states.ReconcileEvent, runner.Options{Repo: p.w.repo, RolesDir: p.w.roles, AI: "hook:pair",
		Forge: "fake:" + p.w.forge, OpenMergeRequest: true}, &states.Gates{})
	p.w.dateLabels(before, p.at)
	p.w.datePushes(p.at)
	p.at = p.at.Add(8 * time.Hour)
}

// until ticks the line, at most max times, until reached holds on the
// issue: the hand-off. Not reached, the test fails with what each tick
// did and which roles were asked.
func (p *pair) until(max int, what string, reached func(forge.FakeItem) bool) forge.FakeItem {
	p.t.Helper()
	for range max {
		p.tick()
		if is := p.item(); reached(is) {
			return is
		}
	}
	is := p.item()
	for _, c := range p.agent.calls {
		p.t.Logf("tick %d: the %s, answered %s", c.Tick, c.Role, filepath.Base(c.Answer))
	}
	p.t.Logf("the issue's body:\n%s\nits comments:\n%s", is.Body, strings.Join(comments(is), "\n----\n"))
	p.t.Fatalf("%s not reached in %d ticks; labels %v, roles asked %v, unexpected calls %v, answers refused %v\nlast tick: %s",
		what, max, is.Labels, p.agent.roles(), p.agent.unexpected, p.agent.errs, p.last.Summary)
	return is
}

// item is the issue as the forge holds it now.
func (p *pair) item() forge.FakeItem {
	p.t.Helper()
	s := p.w.state(p.t)
	is := issueOf(s, p.issue)
	if is == nil {
		p.t.Fatalf("no #%d on the forge", p.issue)
	}
	return *is
}

// comments are the issue's comments' bodies.
func comments(is forge.FakeItem) []string {
	var out []string
	for _, c := range is.Comments {
		out = append(out, c.Body)
	}
	return out
}

// specReview is the spec review the reviewer last recorded on the issue.
func (p *pair) specReview(is forge.FakeItem) *record.SpecReview {
	p.t.Helper()
	r, err := record.ReadSpecReview(comments(is))
	if err != nil {
		p.t.Fatal(err)
	}
	return r
}

// chain is the roles asked, the checks inside a role's step left out:
// the judge (how a finding is checked is step 3's to change, inventory
// R12, R13) and the tester's second reader (T26). Neither is a hand-off.
func (p *pair) chain() []string {
	return slices.DeleteFunc(p.agent.roles(), func(r string) bool { return r == "judge" || r == secondReader })
}

// count is the calls of role so far.
func (p *pair) count(role string) int {
	n := 0
	for _, c := range p.agent.calls {
		if c.Role == role {
			n++
		}
	}
	return n
}

// asked says whether the role was asked on the tick.
func (p *pair) asked(role string, tick int) bool {
	return slices.ContainsFunc(p.agent.calls, func(c scriptedCall) bool { return c.Role == role && c.Tick == tick })
}

// taskOf is the task the role was given on its n-th call, from 1.
func (p *pair) taskOf(role string, n int) string {
	for _, c := range p.agent.calls {
		if c.Role == role {
			if n--; n == 0 {
				return c.Task
			}
		}
	}
	p.t.Fatalf("the %s was not asked %d times: %v", role, n, p.agent.roles())
	return ""
}

func hasLabel(is forge.FakeItem, l string) bool { return slices.Contains(is.Labels, l) }

// TestPairChainConfigLoads: the chain's config reads as the engine reads it,
// its routing and its gate, on the simulator's repository.
func TestPairChainConfigLoads(t *testing.T) {
	p := newPair(t, chainConfig, forge.FakeItem{ID: 1, Title: "x", Body: "x"}, nil)
	if !slices.Equal(p.w.cfg.Events["issue"], []string{"product-owner", "reviewer", "tester", "developer"}) {
		t.Errorf("the issue's chain: %v", p.w.cfg.Events["issue"])
	}
	g, err := gate.Load(p.w.repo, "static")
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Checks) != 1 || !strings.Contains(g.Checks[0].Run, "-fsyntax-only") {
		t.Errorf("the static gate: %+v", g)
	}
}
