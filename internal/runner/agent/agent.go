// Package agent runs the "propose" step: it gives the role's question to a
// coding agent and collects its proposals in out/intentions.yaml.
package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// ErrUnavailable means the agent could not be reached for a reason outside the
// role: quota, authentication, network, not installed. The run ends as
// blocked-external if the role cannot pass without it.
var ErrUnavailable = errors.New("agent unavailable")

// transient is what an agent's provider says of a failure that passes on
// its own: an overload (529, overloaded_error), a server error (API Error
// 500, 502, 503, 504). Quota, login and network are not: asked again at
// once, they fail the same. A bare "overloaded" in prose is not enough.
var transient = regexp.MustCompile(`(?i)overloaded_error|\b529\b|api error: 50[0234]\b`)

// Transient says whether an agent unavailable failed for a reason that
// passes on its own, worth asking again once after a pause.
func Transient(err error) bool {
	return errors.Is(err, ErrUnavailable) && transient.MatchString(err.Error())
}

// unauthorized is what an agent's provider says of a login it refuses:
// a 401, its token wrong or expired.
var unauthorized = regexp.MustCompile(`(?i)api error: 401\b|authentication_error|failed to authenticate`)

// refused is the first call of this process whose login the agent's
// provider refused; nil before.
var refused error

// Refused is the call of this process whose login the agent's provider
// refused, nil before: asked again, every call fails the same, so none is
// made after it in the process, one run or one beat of the line.
func Refused() error { return refused }

// Refuse keeps err as Refused when it says the agent's login was refused.
func Refuse(err error) {
	if refused == nil && errors.Is(err, ErrUnavailable) && unauthorized.MatchString(err.Error()) {
		refused = err
	}
}

// ErrInvalidOutput means the agent answered, but not with proposals the engine
// can read. Its answer is dropped, as if it had proposed nothing.
var ErrInvalidOutput = errors.New("agent answered without valid proposals")

// ErrOverBudget means the prompt is over the role's context budget, and
// was not put before the agent as it is: the run reads the task in parts
// then, or asks it whole (Request.PastBudget). A size never stops a call.
var ErrOverBudget = errors.New("prompt over the context budget")

// pastWindow is how an agent says its prompt is past its model's context
// window: the one limit no setting moves.
var pastWindow = regexp.MustCompile(`(?i)prompt is too long|input is too long|context[ _-]?(window|length)|maximum context|too many (input )?tokens|exceeds? the model'?s? (context|maximum)`)

// PastWindow says whether a call failed because its prompt is past the
// model's context window, as the agent said it.
func PastWindow(err error) bool {
	return errors.Is(err, ErrUnavailable) && pastWindow.MatchString(err.Error())
}

// waitAfterTimeout is how long a call ended at its time still waits for a
// child of the agent's left holding its output: the wait ends then, and the
// call's time stays what the run allows (ADR-0050).
const waitAfterTimeout = time.Second

// settled is a call's error once the agent's process is done: an agent
// that answered and exited, a child of its keeping the output open past
// waitAfterTimeout, answered all the same.
func settled(ctx context.Context, err error) error {
	if errors.Is(err, exec.ErrWaitDelay) && ctx.Err() == nil {
		return nil
	}
	return err
}

// Request is everything an agent gets for one decision.
type Request struct {
	RunDir string
	Repo   string
	Role   *role.Role
	Tier   string // overrides the role's tier, when a retry steps up
	// MaxTurns is the role's ai-max-turns, the rounds an agent that loops
	// may take: claude's --max-turns, a command's WORKLINE_MAX_TURNS; 0,
	// none (ADR-0056).
	MaxTurns int
	// ReadOnly: the call reads, never writes nor runs a command, whatever
	// its run holds: never a worktree; read tools alone in its read tree
	// (ReadTreeDir), none elsewhere (the tester's second reader, #2326).
	ReadOnly bool
	// PastBudget: the prompt is put before the agent whatever its size
	// against the role's context budget, the run having read its task in
	// parts or chosen to ask it whole; only the model's window bounds it.
	PastBudget bool
	// Task, when set, is the task the agent reads in place of the run's
	// in/task.md, which stays as it was prepared: a task read in parts,
	// its answering call given the first part and the notes on the others.
	Task string
}

// TaskOf is the task req puts before the agent: req.Task, else the
// run's in/task.md.
func TaskOf(req Request) (string, error) {
	if req.Task != "" {
		return req.Task, nil
	}
	data, err := os.ReadFile(filepath.Join(req.RunDir, "in", "task.md"))
	return string(data), err
}

// tier is the tier asked of the agent: the role's, unless a retry stepped up.
func (r Request) tier() string {
	if r.Tier != "" {
		return r.Tier
	}
	return r.Role.Model.Tier
}

// Call records one question put to an agent: what was asked, and what
// answered. A tier names a newer model from one release to another, an alias
// on its own: a score is only worth something next to the exact model.
type Call struct {
	Agent  string `json:"agent"`
	Task   string `json:"task,omitempty"` // the kind of task, when pre named one
	For    string `json:"for,omitempty"`  // what it answered: a part (1-correctness), a judge's question (judge/03)
	Tier   string `json:"tier,omitempty"`
	Effort string `json:"effort,omitempty"` // the role's level, before the agent maps it
	Asked  string `json:"asked,omitempty"`  // the model named to the agent: an alias or an exact id
	Model  string `json:"model,omitempty"`  // the one that wrote the answer, as the agent reports it
	// What the call used, side calls included, as the agent reports it. On a
	// subscription the tokens are what counts; the cost is the list price.
	TokensIn     int     `json:"tokens-in,omitempty"`            // the whole input, cache included
	TokensCached int     `json:"tokens-cached,omitempty"`        // the part of it read from cache
	TokensCacheW int     `json:"tokens-cache-written,omitempty"` // the part of it written to cache
	TokensOut    int     `json:"tokens-out,omitempty"`
	CostUSD      float64 `json:"cost-usd,omitempty"`
	Seconds      float64 `json:"seconds"`
	// Turns: the rounds the agent took, as it reports them (an agent that
	// loops, ADR-0056); TimeCut: the engine stopped waiting on it, the
	// run's ai-max-seconds spent, its process group killed.
	Turns   int  `json:"turns,omitempty"`
	TimeCut bool `json:"time-cut,omitempty"`
	// Tools: how many times it used each tool, as it reports them
	// (claude in a worktree, ADR-0056).
	Tools map[string]int `json:"tools,omitempty"`
	// Reads: the files it read in its read tree, each `<blob> <path>`,
	// the blob from the tree's commit; a path out of the tree as it gave
	// it (ADR-0063 §3: a role with read tools logs what it read).
	Reads []string `json:"reads,omitempty"`
	// Failed: why the call failed, its time aside (TimeCut): the agent
	// unreachable, exited in error, or its answer unread.
	Failed string `json:"failed,omitempty"`
	// Mended: what the engine fixed of the answer before reading it (Mend).
	Mended []string `json:"mended,omitempty"`
}

// Fresh is what a call spent that its cache did not hold: its input not
// read from cache (cache writes included) and its output. A cap holds
// it: an agent that loops reads its context back each turn, so cache
// reads, a tenth of the price of fresh input, dominate its total and are
// recorded apart (ADR-0056, step 7).
func (c Call) Fresh() int { return c.TokensIn - c.TokensCached + c.TokensOut }

// ReadsFiles says the agent spec names an agent that reads the project's
// files itself, given a read tree (ReadTreeDir): claude, with Read, Glob
// and Grep. A cmd: agent, a fake, none: no (ADR-0063 §8).
func ReadsFiles(spec string) bool {
	return spec == "claude" || strings.HasPrefix(spec, "claude:")
}

// Agent answers the question in in/task.md by writing out/intentions.yaml,
// and says what answered, even when it fails.
type Agent interface {
	Propose(Request) (Call, error)
}

// Parse turns an agent spec into an agent. "none" (or "") returns nil: no agent.
//
//	none                  no AI: the role runs its checks alone
//	claude                Claude Code, headless (claude -p), on the model the release names for the role's tier
//	claude:<model>        on that model, whatever the tier: an alias (sonnet) or an exact id
//	claude:<model>@<effort>, claude:@<effort>
//	                      and at that effort (none, low, medium, high, max), whatever the role's
//	cmd:<script>          runs <script> with sh -c: the prompt in, the proposals out (command.go)
//	fake:<file>           replays the proposals in <file> (conformance tests)
//	unavailable:<reason>  fails like an agent whose quota or login is gone
func Parse(spec string) (Agent, error) {
	switch {
	case spec == "" || spec == "none":
		return nil, nil
	case spec == "claude":
		return claude{}, nil
	case strings.HasPrefix(spec, "claude:"):
		model, effort, _ := strings.Cut(strings.TrimPrefix(spec, "claude:"), "@")
		if _, ok := claudeEffort[effort]; effort != "" && !ok {
			return nil, fmt.Errorf("agent %q: unknown effort %q (known: none, low, medium, high, xhigh, max)", spec, effort)
		}
		if model == "" && effort == "" {
			return nil, fmt.Errorf("agent %q: name a model, an effort, or both (claude:sonnet@high)", spec)
		}
		return claude{model: model, effort: effort}, nil
	case strings.HasPrefix(spec, "cmd:"):
		if strings.TrimSpace(strings.TrimPrefix(spec, "cmd:")) == "" {
			return nil, fmt.Errorf("agent %q: name the command to run (cmd:<command>)", spec)
		}
		return command{script: strings.TrimPrefix(spec, "cmd:")}, nil
	case strings.HasPrefix(spec, "fake:"):
		return fake{file: strings.TrimPrefix(spec, "fake:")}, nil
	case strings.HasPrefix(spec, "unavailable:"):
		return unavailable{reason: strings.TrimPrefix(spec, "unavailable:")}, nil
	case strings.HasPrefix(spec, "hook:"):
		if a, ok := hooked[strings.TrimPrefix(spec, "hook:")]; ok {
			return a, nil
		}
		return nil, fmt.Errorf("agent %q: no agent hooked under that name in this process", spec)
	}
	return nil, fmt.Errorf("unknown agent %q (known: none, claude, claude:<model>@<effort>, cmd:<command>, fake:<file>, unavailable:<reason>)", spec)
}

// hooked are the agents a Go test set in this process (Hook): the line
// simulator's (ADR-0063), whose state lasts across the ticks it runs.
var hooked = map[string]Agent{}

// Hook makes `hook:<name>` answer with a, until the returned func undoes it.
func Hook(name string, a Agent) func() {
	hooked[name] = a
	return func() { delete(hooked, name) }
}

// Forget ends a beat run in this process, as a new process would: a login
// refused in it is forgotten. The line's simulator calls it after each
// tick; the engine, one beat a process, never does.
func Forget() { refused = nil }

type fake struct{ file string }

// fakeCalls counts, per fixture, the calls this engine made of it: a fixture
// answering each call differently gives the Nth call its Nth answer.
var fakeCalls = map[string]int{}

// Propose replays the fixture: a list of proposals, the same for every call,
// or `calls: [[...], [...]]`, one list a call in order, the last past the end,
// each call saying it used `tokens-in` and `tokens-out` when the file says so.
func (f fake) Propose(r Request) (Call, error) {
	call := Call{Agent: "fake", Tier: r.tier(), Effort: r.Role.Model.Effort, Asked: r.tier(),
		Model: strings.TrimSuffix(filepath.Base(f.file), ".yaml")}
	data, err := os.ReadFile(f.file)
	if err != nil {
		return call, fmt.Errorf("fake agent: %w", err)
	}
	if r.ReadOnly {
		// A read-only call is given claude's read tools alone: recorded,
		// none used, so a case sees what the call was given.
		call.Tools = map[string]int{}
		for _, t := range strings.Split(claudeReadTools, ",") {
			call.Tools[t] = 0
		}
	}
	n := fakeCalls[f.file]
	fakeCalls[f.file]++
	var byCall struct {
		Calls     []any `yaml:"calls"`
		TokensIn  int   `yaml:"tokens-in"`
		TokensOut int   `yaml:"tokens-out"`
	}
	yaml.Unmarshal(data, &byCall)
	call.TokensIn, call.TokensOut = byCall.TokensIn, byCall.TokensOut
	if len(byCall.Calls) > 0 {
		if data, err = yaml.Marshal(byCall.Calls[min(n, len(byCall.Calls)-1)]); err != nil {
			return call, fmt.Errorf("fake agent: %w", err)
		}
	}
	return call, os.WriteFile(filepath.Join(r.RunDir, "out", "intentions.yaml"), data, 0o644)
}

type unavailable struct{ reason string }

func (u unavailable) Propose(r Request) (Call, error) {
	return Call{Agent: "unavailable", Tier: r.tier(), Effort: r.Role.Model.Effort}, fmt.Errorf("%w: %s", ErrUnavailable, u.reason)
}
