package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
)

// callAgent asks the agent and records each call. A call its provider
// failed for a passing overload (agent.Transient: a 529, a 5xx) is asked
// again once, after a pause: one burst never leaves a run, or a lens, not
// done, its failure read as an answer of nothing.
//
// A prompt over the role's context budget is read in parts (inParts):
// the budget sizes a reading, it never refuses one.
func callAgent(ag agent.Agent, req agent.Request, task, runDir string, res *Result) error {
	err := callAgentOnce(ag, req, task, runDir, res)
	if errors.Is(err, agent.ErrOverBudget) && !req.PastBudget {
		return inParts(ag, req, task, runDir, res, err)
	}
	if !errors.Is(err, agent.ErrUnavailable) || !agent.Transient(err) || res.overBudget() {
		return err // the run's tokens spent: no pause for a call it may not make
	}
	pause, how := retryPause()
	if left, capped := res.timeLeft(); capped && left <= pause {
		return err // the run's wait (ai-max-seconds) ends before the pause would
	}
	where := ""
	if task == "part" {
		where = filepath.Base(req.RunDir)
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "agent-asked-again", Where: where, Level: "warn",
		Message: fmt.Sprintf("the agent's provider failed for a passing reason (%s): asked again once, after %s%s", err.Error(), pause, how)})
	time.Sleep(pause)
	return callAgentOnce(ag, req, task, runDir, res)
}

// retryPause is how long a call failed for a passing overload waits
// before it is asked again: WORKLINE_RETRY_PAUSE, a duration (`30s`) or
// a number of seconds, else 60 s; how says a value it could not read.
func retryPause() (time.Duration, string) {
	v := strings.TrimSpace(os.Getenv("WORKLINE_RETRY_PAUSE"))
	if v == "" {
		return 60 * time.Second, ""
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 0 {
		return time.Duration(n * float64(time.Second)), ""
	}
	if d, err := time.ParseDuration(v); err == nil && d >= 0 {
		return d, ""
	}
	return 60 * time.Second, fmt.Sprintf(" (WORKLINE_RETRY_PAUSE %q is no duration nor number of seconds: 60s taken)", v)
}

// callAgentOnce asks the agent once and records the call: in the result,
// and with the run (out/calls.jsonl), what it cost, to be read afterwards.
func callAgentOnce(ag agent.Agent, req agent.Request, task, runDir string, res *Result) error {
	if err := agent.Refused(); err != nil {
		return err // its login refused already in this process: not asked
	}
	if res.overBudget() {
		res.capped = true
		return errTokensSpent
	}
	bounded, ok := res.bounded(req.Role)
	if !ok {
		return errTimeSpent
	}
	req.Role, req.MaxTurns = bounded, res.maxTurns
	limit, _ := req.Role.Model.AnswerTimeout()
	phase(req.Role.Name, "asks its agent, "+limit.String()+" at most")
	start := time.Now()
	call, err := ag.Propose(req)
	agent.Refuse(err)
	if errors.Is(err, agent.ErrOverBudget) {
		res.called()
		return err // refused before the call: nothing asked, nothing spent
	}
	err = res.cutShort(err)
	call.TimeCut = errors.Is(err, errTimeSpent)
	// Every failed call is recorded, for the audit; a call asked again
	// that answers supersedes it, as the developer reads only the last.
	if err != nil && !call.TimeCut {
		call.Failed = err.Error()
	}
	res.AgentCalls++
	call.Seconds = math.Round(time.Since(start).Seconds()*10) / 10
	call.Task = task
	if task == "part" {
		call.For = filepath.Base(req.RunDir)
	}
	res.Calls = append(res.Calls, call)
	if data, err := json.Marshal(call); err == nil {
		if f, err := os.OpenFile(filepath.Join(runDir, "out", "calls.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.Write(append(data, '\n'))
			_ = f.Close()
		}
	}
	// What the engine mended of the answer before reading it is said:
	// the answer as it came stays in out/agent-answer.txt.
	for _, m := range call.Mended {
		where := ""
		if task == "part" {
			where = filepath.Base(req.RunDir)
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-mended", Where: where, Level: "warn", Message: m})
	}
	if n := agent.Notice(agent.Seen(), call); n != "" {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "model-changed", Level: "warn", Message: n})
	}
	return err
}
