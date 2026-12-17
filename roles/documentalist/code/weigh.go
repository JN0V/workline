package documentalist

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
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

// reasonSaid is the agent's reason for a point, as a finding says it.
func reasonSaid(why string) string {
	if why == "" {
		return "the agent gave no reason"
	}
	return fmt.Sprintf("the agent's reason: %q", why)
}

// grown weighs each doc a fix makes longer than a tenth of it: its body,
// the frontmatter aside. The diff goes to the judge, with the agent's
// reason. A propagation (mayGrow) says what the product gained: not weighed.
func grown(w *weighing, before, after map[string]string, reasons map[string]string, mayGrow bool) error {
	if mayGrow {
		return nil
	}
	for _, p := range slices.Sorted(maps.Keys(after)) {
		was, now := before[p], after[p]
		n, o := len(scan(now)), len(scan(was))
		if now == was || n <= o+o/10 {
			continue
		}
		d, err := unifiedDiff(p, was, now, 3)
		if err != nil {
			return err
		}
		w.weigh(verdict.Finding{Rule: "patch-grows", Where: p,
			Message: fmt.Sprintf("the fix makes the doc %d lines longer, past a tenth of it (%d); kept, said, its added lines put to a judge against the sources the task gave; %s", n-o, o/10, reasonSaid(reasons[p]))},
			fmt.Sprintf("%s grows by %d lines, past a tenth of it (%d); %s. Does each line it adds say what the sources show, and nothing they do not?\n\n```diff\n%s```", p, n-o, o/10, reasonSaid(reasons[p]), d))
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
