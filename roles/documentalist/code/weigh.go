package documentalist

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/runner/role"
)

// A size is an indicator a judgement answers, never a refusal on its own: a
// fix that grows a doc past a tenth of it, a line a dedupe moves keeping
// fewer of its words than the other doc holds, a split's pointer longer than
// the task says, a budget a patch makes a doc cross. Each is said, a
// warning; what can be untrue in it — a line added the code does not back, a
// passage lost on its way, a pointer saying something new — is put to the
// judge once post passes, with the task the agent was given. A no refuses
// the answer for that fact, and the agent is asked again with it; a judge
// that cannot answer, or no judge, leaves it said.

// weighing is what a run's judgement says past an indicator, and asks.
type weighing struct {
	said []verdict.Finding
	asks []string // each point the judge weighs, with what it needs
}

// weigh says a point past an indicator, a warning, and puts it to the
// judge (ask); with no ask, nothing in it is the judge's.
func (w *weighing) weigh(f verdict.Finding, ask string) {
	f.Level = "warn"
	w.said = append(w.said, f)
	if ask != "" {
		w.asks = append(w.asks, ask)
	}
}

// judgeWeighs is the question put to the judge.
const judgeWeighs = "The documentalist's agent proposed a change to docs that crosses a size the documentalist weighs, never refuses on its own; each point below says what to weigh. " +
	"Is each true: every line it names says what the sources in the task show, and nothing they do not; every passage moved is still said where it went; every pointer only points? " +
	"Answer yes when every point holds; no, naming the point and the line that does not."

// ask writes the question for the judge (out/judge.yaml), or none: a
// judge that cannot answer leaves what it weighs said (`unjudged: said`).
func (w *weighing) ask(runDir string) error {
	file := filepath.Join(runDir, "out", "judge.yaml")
	if len(w.asks) == 0 {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var b strings.Builder
	b.WriteString("## What the documentalist weighs\n\n")
	for i, a := range w.asks {
		fmt.Fprintf(&b, "### Point %d\n\n%s\n\n", i+1, strings.TrimSpace(a))
	}
	if task, err := os.ReadFile(filepath.Join(runDir, "in", "task.md")); err == nil && len(task) > 0 {
		b.WriteString("## The task the agent was given\n\n" + string(task))
	}
	return writeYAML(file, map[string]string{"question": judgeWeighs, "material": b.String(), "unjudged": "said"})
}

// growthReasons are the reasons the agent gave for a doc's growth: a note
// {doc, grows}, by doc.
func growthReasons(intents []intent.Intention) map[string]string {
	out := map[string]string{}
	for _, in := range intents {
		n, ok := in.Value.(map[string]any)
		if in.Kind != "note" || !ok || n["grows"] == nil {
			continue
		}
		doc, _ := n["doc"].(string)
		why := strings.TrimSpace(fmt.Sprint(n["grows"]))
		if doc = strings.TrimPrefix(strings.TrimSpace(doc), "./"); doc != "" && why != "" {
			out[doc] = why
		}
	}
	return out
}

// grown weighs each doc a fix makes longer than percent of it
// (budgets.growth-percent): its body, the frontmatter aside. The diff goes
// to the judge, with the agent's reason. A propagation (mayGrow) says what
// the product gained: not weighed; percent unset, none is.
func grown(w *weighing, before, after map[string]string, reasons map[string]string, percent int, mayGrow bool) error {
	if mayGrow || percent <= 0 {
		return nil
	}
	for _, p := range slices.Sorted(maps.Keys(after)) {
		was, now := before[p], after[p]
		n, o := len(scan(now)), len(scan(was))
		// The share grown, rounded up: past percent exactly where the
		// lines added are past percent of the doc's.
		o1 := max(o, 1)
		g := role.Counted("documentalist", "budgets.growth-percent").Check(percent, ((n-o)*100+o1-1)/o1)
		if now == was || n <= o || g.Level == count.Within {
			continue
		}
		d, err := unifiedDiff(p, was, now, 3)
		if err != nil {
			return err
		}
		g.Of = fmt.Sprintf("of it, %d lines added to %d", n-o, o)
		f := g.Finding("patch-grows", p, count.Kept(reasons[p])+"; its added lines put to a judge against the sources the task gave")
		w.weigh(f, fmt.Sprintf("%s grows: %s. Does each line it adds say what the sources show, and nothing they do not?\n\n```diff\n%s```", p, f.Message, d))
	}
	return nil
}

// budgetRule are the size rules: a patch that makes a doc cross one is
// said, never refused (a size is an indicator); the problem stays
// reported, for a split or a condensing.
var budgetRule = map[string]bool{"doc-too-long": true, "section-too-long": true, "folder-too-long": true,
	"agent-file-too-long": true, "paragraph-too-long": true, "cell-too-long": true}

// crossed says a size problem a patch brings or makes larger: kept, said.
func crossed(w *weighing, p Problem) {
	w.weigh(verdict.Finding{Rule: "patch-introduces", Where: p.Where,
		Message: p.Rule + ": " + p.Message + "; kept, said: a size is weighed, never refused on its own, and stays reported"}, "")
}
