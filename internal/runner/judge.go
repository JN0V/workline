package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/JN0V/workline/internal/base/judgepick"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/judge"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// verify asks the task post left in out/shadow (the reviewer's verifier)
// once post settled its verdict, before the engine reads it: once, never
// again, a cap its call meets changing nothing of the run's; post, run
// again with WORKLINE_SHADOW (`answered`, or why not), applies the answer
// to its verdict and proposals. It tells whether post ran again.
func verify(r *role.Role, o Options, ag agent.Agent, runDir string, env []string, res *Result) (bool, int, error) {
	dir, why := filepath.Join(runDir, "out", "shadow"), "answered"
	if _, err := os.Stat(filepath.Join(dir, "in", "task.md")); err != nil {
		return false, 0, nil
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
		return false, 0, nil // asked already, in an attempt before: never again
	}
	asked := r.ForTask(taskKind(dir)).Asked()
	defer dropWorktree(o.Repo, dir)
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		return false, 0, err
	}
	if ag == nil {
		why = "no agent"
	} else {
		defer func(tokens, seconds bool) { res.capped, res.timeCapped = tokens, seconds }(res.capped, res.timeCapped)
		start := time.Now()
		if err := callAgentOnce(ag, agent.Request{RunDir: dir, Repo: o.Repo, Role: asked, Tier: asked.Model.Tier}, taskKind(dir), runDir, res); err != nil {
			why = err.Error()
			// Cut at its task's limit (model.timeout) or at the run's
			// ai-max-seconds, the reason says so, whatever the agent.
			if limit, lerr := asked.Model.AnswerTimeout(); errors.Is(err, errTimeSpent) ||
				lerr == nil && errors.Is(err, agent.ErrUnavailable) && time.Since(start) >= limit {
				why = "the call timed out after " + time.Since(start).Round(time.Second).String() + ": " + why
			}
		}
	}
	code, err := script(r, "post", o.Repo, append(env[:len(env):len(env)], "WORKLINE_SHADOW="+why))
	return true, code, err
}

// askJudge puts the question a role's judge step could not answer
// (out/judge.yaml: {question, material}) to a judge, at the best independence
// available from the agent that answered (docs/adr/0005-independence-takes-the-best-level-available.md): WORKLINE_JUDGE when set,
// else another Claude model, else the same agent in a context of its own. A
// "no" refuses the proposal with the judge's reason, so the agent is asked
// again; a judge that cannot answer blocks, since nothing unjudged is applied,
// but for a question that weighs an indicator (`unjudged: said`): a count
// never refuses on its own, so unanswered, the proposal is kept and said.
func askJudge(o Options, res *Result, runDir string, v *verdict.Verdict, a *attemptResult) error {
	data, err := os.ReadFile(filepath.Join(runDir, "out", "judge.yaml"))
	if err != nil {
		return nil // nothing the checks could not answer
	}
	var q struct{ Question, Material, Unjudged string }
	if err := yaml.Unmarshal(data, &q); err != nil || q.Question == "" {
		return fmt.Errorf("out/judge.yaml: a question is needed: %v", err)
	}
	unjudged := func(summary, why string) {
		if q.Unjudged == "said" {
			v.Findings = append(v.Findings, verdict.Finding{Rule: "judge-unavailable", Level: "warn",
				Message: why + "; kept, said: what the judge was to weigh is an indicator, never a refusal on its own"})
			return
		}
		a.external = true
		v.Final = false
		v.Status, v.Summary = verdict.Block, summary
		v.Findings = append(v.Findings, verdict.Finding{Rule: "judge-unavailable", Message: why})
	}
	var authorModels []string
	for _, c := range res.Calls {
		if c.Task != "judge" { // an earlier round's judge is not an author
			authorModels = append(authorModels, c.Model)
		}
	}
	last := ""
	if len(authorModels) > 0 {
		last = authorModels[len(authorModels)-1]
	}
	spec := os.Getenv("WORKLINE_JUDGE")
	if spec == "" {
		spec = judgepick.Pick(o.AI, last)
	}
	judgeRole, err := role.Load(o.RolesDir, "judge")
	if err != nil {
		return err
	}
	bounded, ok := res.bounded(judgeRole)
	// Anything but a yes blocks for the answer.
	if !ok {
		unjudged("the judge was not asked", "not asked: "+errTimeSpent.Error())
		return nil
	}
	ans, err := judge.Ask(spec, bounded, q.Question, q.Material)
	err = res.cutShort(err)
	res.Calls = append(res.Calls, ans.Call) // its tokens count too; it is not the role's agent
	level := judgepick.Independence(spec, ans.Model, o.AI, authorModels)
	who := fmt.Sprintf("independence: %s (%s → %s)", level, last, ans.Model)
	switch {
	case err != nil:
		unjudged("the judge could not answer", err.Error()+"; "+who)
	case !ans.Yes:
		v.Final = false
		v.Status, v.Summary = verdict.Block, "the judge refused the proposal"
		v.Findings = append(v.Findings, verdict.Finding{Rule: "judged-no", Message: ans.Why + " (" + who + ")"})
	default:
		v.Findings = append(v.Findings, verdict.Finding{Rule: "judged", Level: "warn", Message: "yes: " + ans.Why + " (" + who + ")"})
	}
	return nil
}

// maxJudgeRounds bounds how often pre or post may ask its judges again: a
// role bounds its own rounds (the tester's judge-read-rounds); past it, a
// question asked again is answered as not asked, and the role settles it.
const maxJudgeRounds = 10

// notAsked answers questions with why they were not asked.
func notAsked(questions []string, why string) error {
	out, _ := yaml.Marshal(map[string]string{"error": why})
	for _, q := range questions {
		if err := os.WriteFile(filepath.Join(filepath.Dir(q), "answer.yaml"), out, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// judgeAnswered are the judge's questions holding an answer.
func judgeAnswered(runDir string) []string {
	answers, _ := filepath.Glob(filepath.Join(runDir, "in", "judge", "*", "answer.yaml"))
	for i, a := range answers {
		answers[i] = filepath.Join(filepath.Dir(a), "question.yaml")
	}
	return answers
}

// askedAgain are the questions pre asks again (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md): answered before
// it ran, it took their answer away, and wrote what the judge read.
func askedAgain(runDir string, answered []string) []string {
	var again []string
	for _, q := range answered {
		if _, err := os.Stat(filepath.Join(filepath.Dir(q), "answer.yaml")); os.IsNotExist(err) {
			if _, err := os.Stat(q); err == nil {
				again = append(again, q)
			}
		}
	}
	return again
}

// askQuestions puts each question pre wrote (in/judge/<key>/question.yaml:
// {question, material}) to a judge, in a context of its own, at the best
// independence available from the agents that answered the run (docs/adr/0005-independence-takes-the-best-level-available.md),
// and writes its answer beside it (answer.yaml: {yes, why, model, judge,
// level}, or {error} when it could not answer). A question saying `reads:
// true` lets its judge ask to read instead (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md): its answer then holds
// its `reads`, or `unsure`, and a no its `quote`. Without an agent, or once
// the run spent its ai-max-tokens, none is asked; the agent unreachable, the
// rest are not asked either. Unlike a post's question, a no refuses nothing:
// pre reads each answer, a finding at a time.
func askQuestions(o Options, ag agent.Agent, runDir string, questions []string, res *Result) error {
	if ag == nil {
		return nil
	}
	sort.Strings(questions)
	var authorModels []string
	for _, c := range res.Calls {
		if c.Task != "judge" && c.Model != "" {
			authorModels = append(authorModels, c.Model)
		}
	}
	last := ""
	if len(authorModels) > 0 {
		last = authorModels[len(authorModels)-1]
	}
	spec := os.Getenv("WORKLINE_JUDGE")
	if spec == "" {
		spec = judgepick.Pick(o.AI, last)
	}
	judgeRole, err := role.Load(o.RolesDir, "judge")
	if err != nil {
		return err
	}
	gone := ""
	for _, file := range questions {
		answer := map[string]any{}
		var q struct {
			Question, Material, Author string
			Reads                      bool // its judge may ask to read first (docs/adr/0045-the-judge-asks-for-the-code-it-needs.md)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err := yaml.Unmarshal(data, &q); err != nil || q.Question == "" {
			return fmt.Errorf("%s: a question is needed: %v", file, err)
		}
		// What an earlier run's agent proposed names its model (author):
		// the judge stands apart from that one (an announced issue, docs/adr/0024-obsolete-is-announced-then-closed-on-silence-and-a-second-judge.md).
		spec, last, authorModels := spec, last, authorModels
		if q.Author != "" {
			last, authorModels = q.Author, []string{q.Author}
			if os.Getenv("WORKLINE_JUDGE") == "" {
				spec = judgepick.Pick(o.AI, last)
			}
		}
		switch {
		case gone != "":
			answer["error"] = "not asked: " + gone
		case res.overBudget():
			res.capped = true
			answer["error"] = "not asked: " + errTokensSpent.Error()
		default:
			bounded, ok := res.bounded(judgeRole)
			if !ok {
				answer["error"] = "not asked: " + errTimeSpent.Error()
				break
			}
			ask := judge.Ask
			if q.Reads {
				ask = judge.AskReading
			}
			ans, err := ask(spec, bounded, q.Question, q.Material)
			err = res.cutShort(err)
			ans.Call.For = "judge/" + filepath.Base(filepath.Dir(file))
			res.Calls = append(res.Calls, ans.Call) // its tokens count too; it is not the role's agent
			res.AgentCalls++
			if data, err := json.Marshal(ans.Call); err == nil { // kept with the run's calls, what it cost
				if f, err := os.OpenFile(filepath.Join(runDir, "out", "calls.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
					_, _ = f.Write(append(data, '\n'))
					_ = f.Close()
				}
			}
			if err != nil {
				answer["error"] = err.Error()
				if errors.Is(err, agent.ErrUnavailable) {
					gone = err.Error()
				}
				break
			}
			answer = map[string]any{"why": ans.Why, "model": ans.Model, "judge": spec,
				"author": last, "level": judgepick.Independence(spec, ans.Model, o.AI, authorModels)}
			switch { // a judge that may read: its reads, or unsure, in place of yes or no
			case len(ans.Reads) > 0:
				answer["reads"] = ans.Reads
			case ans.Unsure:
				answer["unsure"] = true
			default:
				answer["yes"] = ans.Yes
			}
			if ans.Quote != nil {
				answer["quote"] = ans.Quote
			}
		}
		out, err := yaml.Marshal(answer)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(file), "answer.yaml"), out, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// postAsking runs post, then the questions it leaves for a judge
// (out/judge/<key>/question.yaml, as pre's): each asked as pre's are, and
// post run again with their answers (WORKLINE_JUDGED=answered), until it
// asks none (the tester's red proof of a broken build, docs/adr/0065-code-only-what-converges-language-knowledge-in-packs.md). With
// no agent, or past the rounds, a question is answered as not asked.
// Then the task it leaves for the reviewer's verifier, if any (verify).
func postAsking(r *role.Role, o Options, ag agent.Agent, runDir string, env []string, res *Result) (int, error) {
	code, err := script(r, "post", o.Repo, env)
	for round := 1; err == nil; round++ {
		questions := unanswered(filepath.Join(runDir, "out", "judge"))
		if len(questions) == 0 {
			break
		}
		switch {
		case round > maxJudgeRounds+1:
			return 0, fmt.Errorf("post asked its judges again past %d rounds", maxJudgeRounds)
		case ag == nil:
			err = notAsked(questions, "not asked: no agent to judge with")
		case round > maxJudgeRounds:
			err = notAsked(questions, fmt.Sprintf("not asked: past %d rounds of the judge", maxJudgeRounds))
		default:
			err = askQuestions(o, ag, runDir, questions, res)
		}
		if err != nil {
			return 0, err
		}
		code, err = script(r, "post", o.Repo, append(env[:len(env):len(env)], "WORKLINE_JUDGED=answered"))
	}
	if err != nil {
		return code, err
	}
	// The verifier, its verdict settled: asked before it is read, so its
	// answer counts (#2392).
	if again, c, err := verify(r, o, ag, runDir, env, res); again || err != nil {
		return c, err
	}
	return code, err
}

// unanswered are the questions under dir holding no answer yet.
func unanswered(dir string) []string {
	questions, _ := filepath.Glob(filepath.Join(dir, "*", "question.yaml"))
	return slices.DeleteFunc(questions, func(q string) bool {
		_, err := os.Stat(filepath.Join(filepath.Dir(q), "answer.yaml"))
		return err == nil
	})
}
