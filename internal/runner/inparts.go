package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/agent"
	"github.com/JN0V/workline/internal/runner/role"
)

// A task over its role's context budget is read in parts, never refused
// for its size: the budget is the size of one reading, the model's
// context window the one limit. The task's first part is kept for the
// call that answers, which asks what the task asks; each other part is
// asked apart, for notes on what bears on the answer; then the role's
// agent answers once, on the whole: the first part whole, its notes on
// the others. A part past the model's window is not read: the answer
// is told so, and judges what to do with it, its reason said.

// budgetCount is r's context budget as a count, as its role.yaml
// declares it in `counts:`, its far written there: how much one call
// reads. Past it, the task is read in parts; far past, still read whole
// in parts, and asked of who set the budget. A role that declares none,
// a project's own, has the engine's, its far the default.
func budgetCount(r *role.Role) count.Decl {
	if d, ok := r.Counts["context.budget"]; ok {
		d.Name = "context.budget"
		return d
	}
	return count.Decl{Name: "context.budget", Kind: count.Reading, Unit: "tokens", SetBy: "the " + r.Name + "'s role.yaml (context.budget)",
		Past: "read in parts; far past, the product owner is asked whether it is one task"}
}

// readingDir is where the parts of a task read in parts run, in the
// call's own folder.
const readingDir = "reading"

// inPartsTask, in the call's out/, is the task its answering call read
// once its task was read in parts: in/task.md stays as prepared.
const inPartsTask = "task-in-parts.md"

// inParts asks req, whose prompt is over its role's context budget
// (over, agent.ErrOverBudget), as the run reads it: in parts, or whole
// when parts would not help (an answer asked again with its feedback; a
// budget the rest of the prompt fills alone). Its error is the answering
// call's, or the first part's that stops the others (the agent gone, the
// run's tokens or time spent).
func inParts(ag agent.Agent, req agent.Request, task, runDir string, res *Result, over error) error {
	req.PastBudget = true
	where := ""
	if req.RunDir != runDir {
		where = filepath.Base(req.RunDir)
	}
	said := func(rule, message string) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: rule, Where: where, Level: "info", Message: message})
	}
	file := filepath.Join(req.RunDir, "out", inPartsTask)
	if _, err := os.Stat(filepath.Join(req.RunDir, "out", "feedback.md")); err == nil {
		// Asked again with what its first answer needs mended: what
		// the answer added is what the agent needs; the task as it read
		// it, when it read it in parts.
		if read, err := os.ReadFile(file); err == nil {
			req.Task = string(read)
		}
		said("asked-past-the-budget", over.Error()+": asked again whole, with what its first answer needs mended")
		return callAgent(ag, req, task, runDir, res)
	}
	text, err := agent.TaskOf(req)
	if err != nil {
		return err
	}
	tokens, budget := agent.Tokens(len(text)), req.Role.Context.Budget
	if o, past := budgetCount(req.Role).Over(budget, tokens); past {
		// Far past, read all the same: whoever set the budget is asked,
		// once the run ends, whether the task is one (count.Overrun.Ask).
		if err := o.Ask(filepath.Join(runDir, "out"), "", ""); err != nil {
			return err
		}
	}
	room, err := agent.Room(req)
	if err != nil {
		return err
	}
	size := room - len(partHead(99, 99, 99999, 99999, tokens, budget))
	parts := cutInParts(text, size/2, size)
	if size/2 < 1 || len(parts) < 2 {
		said("asked-past-the-budget", over.Error()+": the rest of the prompt alone fills the budget, so parts would not fit it either; asked whole, the model's context window its one limit")
		return callAgent(ag, req, task, runDir, res)
	}
	asked := *req.Role
	asked.Model = req.Role.Model.For("part")
	asked.Intentions, asked.TaskIntentions = []string{"note"}, nil
	var rest strings.Builder
	var pastWindow []string
	for i, p := range parts[1:] {
		n := i + 2
		name := fmt.Sprintf("part-%d-of-%d", n, len(parts))
		dir := filepath.Join(req.RunDir, readingDir, name)
		for _, d := range []string{"in", "out"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				return err
			}
		}
		head := partHead(n, len(parts), p.from, p.to, tokens, budget)
		if err := os.WriteFile(filepath.Join(dir, "in", "task.md"), []byte(head+p.text), 0o644); err != nil {
			return err
		}
		preq := agent.Request{RunDir: dir, Repo: req.Repo, Role: &asked, Tier: asked.Model.Tier, MaxTurns: req.MaxTurns, ReadOnly: true, PastBudget: true}
		err := callAgent(ag, preq, "part", runDir, res)
		fmt.Fprintf(&rest, "## Part %d of %d, lines %d-%d\n\n", n, len(parts), p.from, p.to)
		switch {
		case agent.PastWindow(err):
			// The one physical limit: said, and judged by the answer.
			pastWindow = append(pastWindow, fmt.Sprintf("part %d (lines %d-%d)", n, p.from, p.to))
			res.Findings = append(res.Findings, verdict.Finding{Rule: "part-past-window", Where: where, Level: "warn",
				Message: fmt.Sprintf("part %d of %d of its task, lines %d-%d, about %d tokens, is past the model's context window: %s; the answer on the whole is told so, and judges what to do with it", n, len(parts), p.from, p.to, agent.Tokens(len(p.text)), err.Error())})
			fmt.Fprintf(&rest, "Not read: this part, about %d tokens, is past your model's context window (%s). %s\n\n", agent.Tokens(len(p.text)), err.Error(), pastWindowAsk)
			continue
		case errors.Is(err, agent.ErrInvalidOutput):
			res.Findings = append(res.Findings, verdict.Finding{Rule: "part-unanswered", Where: where, Level: "warn",
				Message: fmt.Sprintf("part %d of %d of its task, lines %d-%d, got notes that do not read (%s): the answer on the whole is told so", n, len(parts), p.from, p.to, err.Error())})
			fmt.Fprintf(&rest, "Read, but its notes did not read (%s): weigh what this part may hold, and say what you could not check.\n\n", err.Error())
			continue
		case err != nil:
			return err
		}
		notes := partNotes(filepath.Join(dir, "out", "intentions.yaml"))
		if notes == "" {
			notes = "(nothing of this part bears on your answer, as you read it)"
		}
		rest.WriteString(notes + "\n\n")
	}
	answer := parts[0].text + "\n\n# The rest of your task, read in parts\n\n" +
		fmt.Sprintf("Your task is about %d tokens, past your role's context budget of %d: it was read in %d parts. Above is part 1, lines %d-%d, whole. "+
			"Each other part was read apart, by you, and what you noted of each follows. Answer once, on the whole task, as you would have read whole: "+
			"weigh what the parts say together, and what a note leaves open. Say in your answer that you read it in parts.\n\n", tokens, budget, len(parts), parts[0].from, parts[0].to) +
		rest.String()
	if err := os.WriteFile(file, []byte(answer), 0o644); err != nil {
		return err
	}
	req.Task = answer
	message := fmt.Sprintf("%s: read in %d parts, the first whole in the call that answers, each other apart for its notes; one answer on the whole (out/%s, what it read)", over.Error(), len(parts), inPartsTask)
	if len(pastWindow) > 0 {
		message += "; past the model's context window, not read: " + strings.Join(pastWindow, ", ")
	}
	said("read-in-parts", message)
	if where == "" {
		res.inParts = len(parts)
	}
	return callAgent(ag, req, task, runDir, res)
}

// pastWindowAsk is what the answer is asked of a part past the model's
// context window.
const pastWindowAsk = "Judge what to do with it, and say in your answer what you chose and why: read it yourself in smaller pieces, or from the repository where it comes from, if you have the tools; " +
	"answer on what you read, naming what you left; or ask a person, saying why only a person can."

// partHead opens a part of a task read in parts, asked apart.
func partHead(n, of, from, to, tokens, budget int) string {
	return fmt.Sprintf("# Part %d of %d of your task, lines %d-%d\n\n"+
		"Your task is about %d tokens, past your role's context budget of %d: it is read in parts. "+
		"Part 1 holds what it asks, and is given whole to the call that answers it; this part is read apart, now, for notes. "+
		"Answer with notes only, no other proposal: each note what this part holds that bears on your answer to the whole task, "+
		"quoting the few words you would act on, and what you would need from another part. Nothing bears on it: answer `[]`.\n\n---\n\n",
		n, of, from, to, tokens, budget)
}

// partNotes are the notes a part answered, each a bullet; other kinds of
// proposal are left out, as a part answers with notes alone.
func partNotes(path string) string {
	in, err := intent.Read(path)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, i := range in {
		if i.Kind != "note" {
			continue
		}
		if n := strings.TrimSpace(noteOf(i.Value)); n != "" {
			b.WriteString("- " + strings.ReplaceAll(n, "\n", "\n  ") + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// part is a share of a task, its lines numbered from 1.
type part struct {
	text     string
	from, to int
}

// cutInParts cuts text into parts on line ends, the first of at most
// first characters, each other of at most size: a line longer than its
// part is cut on a rune. Nil when a part could not hold a character.
func cutInParts(text string, first, size int) []part {
	if first < 1 || size < 1 {
		return nil
	}
	var out []part
	var b strings.Builder
	from, line, last := 1, 0, 0 // last: the line the part's text ends in
	limit := first
	flush := func() {
		if b.Len() > 0 {
			out = append(out, part{text: b.String(), from: from, to: last})
			b.Reset()
			limit = size
		}
	}
	for l := range strings.Lines(text) {
		line++
		if b.Len() > 0 && b.Len()+len(l) > limit {
			flush()
			from = line
		}
		for len(l) > limit-b.Len() {
			cut := limit - b.Len()
			for cut > 0 && !utf8.RuneStart(l[cut]) {
				cut--
			}
			if cut == 0 {
				cut = len(l) // a rune longer than a part: never split
			}
			b.WriteString(l[:cut])
			l, last = l[cut:], line
			flush()
			from = line
			if l == "" {
				break
			}
		}
		if l != "" {
			b.WriteString(l)
			last = line
		}
	}
	flush()
	return out
}
