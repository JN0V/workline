package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
	"go.yaml.in/yaml/v3"
)

// askParts asks each part of a question (in/parts/<name>/task.md), sorted by
// name, in a context of its own, on the tier model.tasks.part names, and puts
// each answer back as in/parts/<name>/answer.yaml. A part answers only what
// the role's part-intentions name — claims, unless it says otherwise; a
// reviewer's lens, findings — which inform and are never applied: a part that
// fails, or answers anything else, is said, and its answer never given back
// as one; why is written beside it, in/parts/<name>/unanswered, its first
// word the kind of failure (unavailable, spent, invalid, refused). Without
// an agent, no part is asked.
//
// A part beside a task-kind naming one of the role's tasks
// (in/parts/<name>/task-kind) is a share of that task too large for one
// call: it is asked as that task is, its instruction, model and
// intentions. Its first part is asked while the run may still spend and
// wait, else the task is not begun; once begun, neither the run's
// ai-max-tokens nor its ai-max-seconds refuses or cuts any of its parts,
// the first included, each asked within its own model.timeout: a spend
// cap never leaves a task half read, and what each part spent and waited
// is counted as any call's. Its
// list followed by prose is read, the prose skipped, said. One
// part out of reach leaves the next asked, its own retry in; two in a row,
// the agent is taken as gone, and the parts after them are not asked.
func askParts(r *role.Role, o Options, ag agent.Agent, runDir string, tasks []string, res *Result) error {
	if ag == nil {
		return nil
	}
	sort.Strings(tasks)
	asLens := *r // a part's needs, and the intentions it may answer with
	asLens.Model = r.Model.For("part")
	asLens.Intentions = r.PartAnswers()
	gone := "" // the agent could not be reached: the other parts would fail the same
	goneKind := ""
	begun := map[string]bool{}   // the tasks asked in parts whose first part was asked
	outInRow := map[string]int{} // a task's parts in a row its agent was out of reach for
	for _, task := range tasks {
		name := filepath.Base(filepath.Dir(task))
		asked, whole := asLens, partTask(r, task)
		if whole != "" {
			asked = *r.ForTask(whole).Asked()
		}
		claims := slices.Equal(asked.Intentions, []string{"claim"})
		unanswered := func(kind, why string) {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "part-unanswered", Where: name, Level: "warn",
				Message: "this part of the question got no answer that can be read (" + why + "): what it holds was judged by no one"})
			_ = os.WriteFile(filepath.Join(filepath.Dir(task), "unanswered"), []byte(kind+": "+why+"\n"), 0o644)
		}
		if gone != "" {
			unanswered(goneKind, "not asked: "+gone)
			continue
		}
		dir := filepath.Join(runDir, "parts", name)
		for _, d := range []string{"in", "out"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				return err
			}
		}
		data, err := os.ReadFile(task)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "in", "task.md"), data, 0o644); err != nil {
			return err
		}
		if whole != "" {
			if err := os.WriteFile(filepath.Join(dir, "in", "task-kind"), []byte(whole+"\n"), 0o644); err != nil {
				return err
			}
		}
		req := agent.Request{RunDir: dir, Repo: o.Repo, Role: &asked, Tier: asked.Model.Tier}
		ask := func() error {
			// A task begun, or begun now while the run may still spend and
			// wait, is read whole: its spend and wait said, never refused nor cut.
			if whole != "" && (begun[whole] || (!res.overBudget() && !res.overTime())) {
				defer func(tokens, seconds, calls int) {
					res.maxTokens, res.maxSeconds = tokens, seconds
					for _, c := range res.Calls[calls:] { // its calls' time on the run's clock all the same
						res.waited += time.Duration(c.Seconds * float64(time.Second))
					}
				}(res.maxTokens, res.maxSeconds, len(res.Calls))
				res.maxTokens, res.maxSeconds = 0, 0
			}
			err := callAgent(ag, req, "part", runDir, res)
			if whole == "" || !errors.Is(err, agent.ErrInvalidOutput) {
				return err
			}
			// A part of a task whose list is followed by prose: the list
			// read, the prose skipped, said; the role reads it in the
			// answer as it came (out/agent-answer.txt), never asked again
			// for it.
			raw, _ := os.ReadFile(filepath.Join(dir, "out", "agent-answer.txt"))
			list, _, mended, ok := agent.BeforeProse(string(raw), asked.Intentions)
			if !ok || os.WriteFile(filepath.Join(dir, "out", "intentions.yaml"), list, 0o644) != nil {
				return err
			}
			for _, m := range mended {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-mended", Where: name, Level: "warn", Message: m})
			}
			return nil
		}
		calls := res.AgentCalls
		err = ask()
		if whole != "" && res.AgentCalls > calls {
			begun[whole] = true
		}
		// An answer that reads not at all is asked for again once, as the
		// main question's is (#138): a lens's text starting with a backtick
		// left a merge request not reviewed whole. The call counts as any
		// other; the second answer not reading either, the part fails.
		firstWhy := ""
		if why := partUnread(err, dir, claims); why != "" && asked.Model.PromoteAfter > 0 {
			firstWhy = why
			if err := readyNextAsk(dir, unreadFeedback(why), "unread"); err != nil {
				return err
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "part-asked-again", Where: name, Level: "warn",
				Message: "the answer to this part did not read (" + why + "): asked for again once, with what the reader said"})
			err = ask()
		}
		if err == nil || errors.Is(err, agent.ErrInvalidOutput) {
			outInRow[whole] = 0 // the agent answered
		}
		invalid := func() string { // an answer unread: both parse errors are said, when asked twice
			if firstWhy != "" {
				return err.Error() + " (first answer: " + firstWhy + ")"
			}
			return err.Error()
		}
		switch {
		case errors.Is(err, agent.ErrOverBudget):
			// Over the context budget, this part alone: the others may fit.
			unanswered("over-budget", err.Error())
			continue
		case errors.Is(err, agent.ErrUnavailable), errors.Is(err, errTokensSpent), errors.Is(err, errTimeSpent):
			kind := "unavailable"
			if errors.Is(err, errTokensSpent) || errors.Is(err, errTimeSpent) {
				kind = "spent"
			}
			unanswered(kind, err.Error())
			if outInRow[whole]++; whole != "" && begun[whole] && outInRow[whole] < 2 {
				continue // a passing failure, this part's alone: the next is asked
			}
			gone, goneKind = err.Error(), kind
			continue
		case errors.Is(err, agent.ErrInvalidOutput) && claims:
			// One item written wrong spoils the whole list for a YAML
			// reader: the items are read one by one, the broken ones kept
			// as unreadable claims, which the role counts as dropped.
			raw, _ := os.ReadFile(filepath.Join(dir, "out", "agent-answer.txt"))
			read, broken, mended := claimsOneByOne(string(raw))
			if read == 0 {
				unanswered("invalid", invalid())
				continue
			}
			res.Findings = append(res.Findings, verdict.Finding{Rule: "part-partly-read", Where: name, Level: "warn",
				Message: fmt.Sprintf("the answer to this part was not valid as a whole: %d claims read one by one, %d that could not be read counted as dropped", read, len(broken))})
			for _, m := range mended {
				res.Findings = append(res.Findings, verdict.Finding{Rule: "answer-mended", Where: name, Level: "warn", Message: m})
			}
			if err := intent.Write(filepath.Join(dir, "out", "intentions.yaml"), append(claimsRead(string(raw)), broken...)); err != nil {
				return err
			}
		case errors.Is(err, agent.ErrInvalidOutput):
			unanswered("invalid", invalid())
			continue
		case err != nil:
			return err
		}
		answers, err := intent.Read(filepath.Join(dir, "out", "intentions.yaml"))
		if err != nil {
			unanswered("invalid", err.Error())
			continue
		}
		var other []string
		for _, c := range answers {
			if !slices.Contains(asked.Intentions, c.Kind) {
				other = append(other, c.Kind)
			}
		}
		if len(other) > 0 {
			if !claims { // a lens proposing to act: refused, as any intention a role may not emit
				res.partRefused = append(res.partRefused, other...)
				res.Findings = append(res.Findings, verdict.Finding{Rule: "intention-refused", Where: name,
					Message: strings.Join(other, ", ") + " is not allowed: a part answers with " + strings.Join(asked.Intentions, ", ") + " only"})
			}
			unanswered("refused", "it answered "+strings.Join(other, ", ")+"; a part answers with "+strings.Join(asked.Intentions, ", ")+" only")
			continue
		}
		answer := []byte("[]\n") // nothing to say of this share is an answer too
		if len(answers) > 0 {
			if answer, err = intent.Marshal(answers); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(task), "answer.yaml"), answer, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// partTask is the role's task a part is a share of, by the task-kind
// beside it (in/parts/<name>/task-kind); "" for a part of a question, a
// lens's or a claim's, asked as parts are.
func partTask(r *role.Role, task string) string {
	data, _ := os.ReadFile(filepath.Join(filepath.Dir(task), "task-kind"))
	kind := strings.TrimSpace(string(data))
	if _, ok := r.Model.Tasks[kind]; !ok {
		return ""
	}
	return kind
}

// partUnread says why a part's answer reads not at all, or "" when it reads,
// in places at least (claims are then read one by one), or when the agent
// gave no answer to read (unreachable, tokens spent).
func partUnread(err error, dir string, claims bool) string {
	if errors.Is(err, agent.ErrInvalidOutput) {
		if claims {
			raw, _ := os.ReadFile(filepath.Join(dir, "out", "agent-answer.txt"))
			if read, _, _ := claimsOneByOne(string(raw)); read > 0 {
				return ""
			}
		}
		return err.Error()
	}
	if err != nil {
		return ""
	}
	if _, rerr := intent.Read(filepath.Join(dir, "out", "intentions.yaml")); rerr != nil {
		return rerr.Error()
	}
	return ""
}

// itemStart is a line that starts a real item (see answerItems): "- " and
// one of the keys an item starts with, bare or quoted, or a flow mapping
// opening with one. Any other key ("- name: x") is the claim's own text.
var itemStart = regexp.MustCompile(`^-[ \t]+(\{[ \t]*)?("(claim|agent-invalid-output)"|'(claim|agent-invalid-output)'|(claim|agent-invalid-output))[ \t]*:([ \t\r]|$)`)

// answerItems cuts an answer into its top-level list items: each starts
// with "- " and the key "claim" or "agent-invalid-output" ("- claim:",
// "-  claim :", "- 'claim':") or a flow mapping ("- {claim: x}") at the start
// of a line, and runs to the next, or to a fence. Every other line in
// between is the item's, one at the start of the line too (code pasted as
// it is, a list line "- foo" or "- name: x" included), so an item never reads from text
// cut short.
func answerItems(answer string) []string {
	var items []string
	open := false
	lines := strings.Split(answer, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1] // the answer's final newline, not a line
	}
	for _, l := range lines {
		switch {
		case itemStart.MatchString(l):
			items, open = append(items, l+"\n"), true
		case strings.HasPrefix(l, "```"):
			open = false
		case open:
			items[len(items)-1] += l + "\n"
		}
	}
	return items
}

// claimsRead are the items of an answer that read as a claim each.
func claimsRead(answer string) []intent.Intention {
	var out []intent.Intention
	for _, item := range answerItems(answer) {
		item, _ = agent.Mend(item)
		var one []map[string]any
		if yaml.Unmarshal([]byte(item), &one) == nil && len(one) == 1 && len(one[0]) == 1 && one[0]["claim"] != nil {
			out = append(out, intent.Intention{Kind: "claim", Value: one[0]["claim"]})
		}
	}
	return out
}

// claimsOneByOne counts the items that read as claims, and returns the
// others as claims with nothing to check, which the role drops, and what
// was mended of those read (agent.Mend).
func claimsOneByOne(answer string) (int, []intent.Intention, []string) {
	read := len(claimsRead(answer))
	var broken []intent.Intention
	var mended []string
	for _, item := range answerItems(answer) {
		item, said := agent.Mend(item)
		var one []map[string]any
		if yaml.Unmarshal([]byte(item), &one) != nil || len(one) != 1 || len(one[0]) != 1 || one[0]["claim"] == nil {
			broken = append(broken, intent.Intention{Kind: "claim", Value: map[string]any{"unreadable": strings.TrimSpace(item)}})
			continue
		}
		mended = append(mended, said...)
	}
	return read, broken, mendedTogether(mended)
}

// mendedTogether sums what was mended item by item into one line per kind
// of mending, as for a whole answer: "2 block(s) …" and "1 block(s) …"
// make "3 block(s) …".
func mendedTogether(said []string) []string {
	var kinds []string
	count := map[string]int{}
	for _, s := range said {
		var n int
		kind := strings.TrimLeft(s, "0123456789")
		if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
			n, kind = -1, s // no count to sum: said as it is
		}
		if _, ok := count[kind]; !ok {
			kinds = append(kinds, kind)
		}
		count[kind] += n
	}
	var out []string
	for _, k := range kinds {
		if count[k] < 0 {
			out = append(out, k)
			continue
		}
		out = append(out, fmt.Sprint(count[k])+k)
	}
	return out
}
