package runner

import (
	"errors"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// AIWaitsReady is what Result.AIWaits and WORKLINE_AI_WAITS hold on a
// draft: the agent waits for the merge request to be marked ready.
const AIWaitsReady = "ready"

// AIJudgedAtReady is what WORKLINE_AI_WAITS holds on a push after ready,
// for a role whose agent judged the merge request once, at ready.
const AIJudgedAtReady = "judged-at-ready"

// Result is what a run reports.
type Result struct {
	Status     string            `json:"status"`
	Summary    string            `json:"summary,omitempty"`
	Findings   []verdict.Finding `json:"findings,omitempty"`
	AgentCalls int               `json:"agent-calls"`
	Calls      []agent.Call      `json:"calls,omitempty"` // each call: what was asked, what answered
	Applied    []string          `json:"applied"`
	Refused    []string          `json:"refused"`
	Handoffs   []any             `json:"handoffs,omitempty"` // next roles asked for; routing runs them
	Notes      []string          `json:"notes,omitempty"`    // what the agent left for a person: a round's notes each
	RunDir     string            `json:"run-dir"`
	ToApply    bool              `json:"to-apply,omitempty"` // judged with NoApply: `workline apply` still has work
	// Pending: the run folders `workline apply` is given, one a round, when
	// a run judged with NoApply went round, each round a merge request of
	// its own (docs/adr/0013-what-was-judged-is-not-asked-again.md's amendment).
	Pending      []string `json:"pending,omitempty"`
	MergeRequest int      `json:"merge-request,omitempty"` // the merge request the patches went to
	// Issues and Waiting are a role keeping a backlog's links, for the
	// job's summary (docs/adr/0038-the-product-owner-proposes-on-the-issue-a-person-answers-there.md): the address of the forge's issues, an
	// issue's number after it making its page; the saved filter of what
	// waits on a person, workline:proposed.
	Issues  string `json:"issues,omitempty"`
	Waiting string `json:"waiting,omitempty"`
	// AIWaits is why the run's agent was set aside: "ready", a merge
	// request still a draft (DraftInput); "" when it had its agent, or
	// none was set.
	AIWaits string `json:"ai-waits,omitempty"`
	// NoVerdict: the run ended with no verdict read from its post
	// (ErrNoVerdict): nothing it did was applied, its work lost (#953).
	NoVerdict bool `json:"no-verdict,omitempty"`
	// LoginRefused: the run passed on its rules alone and is
	// blocked-external only because its agent's login was refused.
	LoginRefused bool `json:"login-refused,omitempty"`
	maxTokens    int  // the role's ai-max-tokens: what the run may spend; 0, no cap
	// maxSeconds is the role's ai-max-seconds: how long the run may wait on
	// its agents, their calls' time added up, never what runs between
	// them (a proof's test run); 0, no cap. waited is the calls' time so
	// far; callSince, the call under way, zero between calls.
	maxSeconds int
	// maxTurns is the role's ai-max-turns, told to each agent; 0, none
	// (docs/adr/0056-the-developers-agent-works-in-a-sandbox-with-tools.md).
	maxTurns    int
	waited      time.Duration
	callSince   time.Time
	timeCapped  bool     // an answer was not waited for, or a call not made, the run having waited maxSeconds
	proposed    []string // the merge requests' tasks earlier rounds proposed, with NoApply, not opened yet
	then        string   // the task this round asks alone, once the others are done (in/then)
	thenAsked   []string // the tasks the run went round once for: never twice
	capped      bool     // a call was refused, the run having spent maxTokens
	askedAgain  bool     // the attempt asks again, with what the first answer needs mended
	readSecond  bool     // the tester's second reader was asked of an answer this run: never twice
	inParts     int      // the parts its task was read in, past the role's context budget; 0 when read whole
	partRefused []string // what the parts answered and may not: refused with them
}

// errTokensSpent refuses a call once the run has spent its ai-max-tokens.
var errTokensSpent = errors.New("the run spent its ai-max-tokens")

// errTimeSpent ends a call, or refuses one, once the run has waited its
// ai-max-seconds on its agents.
var errTimeSpent = errors.New("the run waited its ai-max-seconds on its agents")

// timeLeft is how long the run may still wait on its agents; capped is
// false when its role sets no ai-max-seconds.
func (res *Result) timeLeft() (left time.Duration, capped bool) {
	if res.maxSeconds <= 0 {
		return 0, false
	}
	left = time.Duration(res.maxSeconds)*time.Second - res.waited
	if !res.callSince.IsZero() {
		left -= time.Since(res.callSince)
	}
	return left, true
}

// called ends the call under way on the run's clock: its time is added
// to what the run waited.
func (res *Result) called() {
	if !res.callSince.IsZero() {
		res.waited += time.Since(res.callSince)
		res.callSince = time.Time{}
	}
}

// overTime says whether the run has waited on its agents what its role allows.
func (res *Result) overTime() bool {
	left, capped := res.timeLeft()
	return capped && left <= 0
}

// bounded is a role whose one answer may take no longer than what the run
// may still wait, its own model.timeout when that is shorter; ok is false
// when the run may wait no more. ok, the call starts on the run's clock,
// until cutShort.
func (res *Result) bounded(r *role.Role) (_ *role.Role, ok bool) {
	left, capped := res.timeLeft()
	if !capped {
		return r, true
	}
	if left < time.Millisecond { // what is left would not write as a timeout
		res.timeCapped = true
		return r, false
	}
	res.callSince = time.Now()
	if own, err := r.Model.AnswerTimeout(); err == nil && own <= left {
		return r, true
	}
	cut := *r
	cut.Model.Timeout = left.Round(time.Millisecond).String()
	return &cut, true
}

// cutShort ends the call on the run's clock, and turns an agent's failure
// into errTimeSpent when the run's wait ran out meanwhile: the answer was
// not waited for, past ai-max-seconds.
func (res *Result) cutShort(err error) error {
	res.called()
	if err == nil || !errors.Is(err, agent.ErrUnavailable) || !res.overTime() {
		return err
	}
	res.timeCapped = true
	return errTimeSpent
}

// tokensSpent adds up what the run's calls used, as the agents reported it:
// the fresh tokens, cache reads apart (agent.Call.Fresh).
func (res *Result) tokensSpent() int {
	n := 0
	for _, c := range res.Calls {
		n += c.Fresh()
	}
	return n
}

// overBudget says whether the run has spent what its role allows.
func (res *Result) overBudget() bool {
	return res.maxTokens > 0 && res.tokensSpent() >= res.maxTokens
}
