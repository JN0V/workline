package states

// A loop's guard judged (max-hops): its number stays, said each time it
// is reached; what happens at it is the product owner's judgement, a
// person only when that judgement names one. Woken first on the issue in
// its state, told the count, it weighs the issue's history and answers
// with the acts of a blocked issue read again (record.GuardSaid): on, in
// its state, whose role runs then in the same step; to refine, another
// course; or to Blocked, for a person. The product owner's own state,
// refine, is weighed in its own run, told the same. With no agent, or
// its run ended other than pass, no judgement can come: Blocked, for a
// person, said. Its agent failed or its answer unread: nothing moves,
// weighed again at the next run.

import (
	"fmt"
	"maps"
	"slices"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// judgeInputs are the inputs telling the product owner its guard: why
// the line reached it, and the state it is in, where it may send it on.
func judgeInputs(st stateStep, in map[string]string) map[string]string {
	out := maps.Clone(in)
	if out == nil {
		out = map[string]string{}
	}
	out[inputname.RevisitInput], out[inputname.RevisitFromInput] = st.judge, st.from.Name
	return out
}

// unjudged blocks st's issue for a person when no judgement can come at
// its guard: the run has no agent. Said; false when one can come.
func unjudged(res *Result, f forge.Forge, o runner.Options, st *stateStep) bool {
	if o.AI != "none" {
		return false
	}
	why := st.judge + "; no agent weighs it (`--ai none`): a person does"
	res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-blocked", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue), Message: why + ": moved to " + BlockedState})
	st.write.Record = blocking(st.write.Record, st.from.Name, why, commentsOf(f, st.write.Issue), clock())
	st.write.Blocked = why
	return true
}

// commentsOf are issue id's comments on f, none when they do not read:
// the next comment is news.
func commentsOf(f forge.Forge, id int) []string {
	b, ok := f.(forge.Backlog)
	if !ok {
		return nil
	}
	comments, _ := b.Comments(forge.Target{Kind: "issue", ID: id})
	return comments
}

// hopsJudged runs the product owner on st's issue at its guard, before
// its state's role, and reads its judgement: on, the role runs (true);
// moved, to refine or to Blocked for a person, the role does not, the
// record to keep in st. status: its run's, an outside failure stopping
// the step; its agent failed, or its answer unread, one too: no
// judgement came, nothing moves.
func hopsJudged(res *Result, cfg *routing.Config, f forge.Forge, o runner.Options, st *stateStep) (on bool, status string) {
	where := fmt.Sprintf("#%d", st.write.Issue)
	jo := o
	jo.Role, jo.Inputs = record.Keeper, judgeInputs(*st, o.Inputs)
	before, steps := len(res.Findings), len(res.Steps)
	_, status = runRole(res, cfg, jo, 0)
	if status == verdict.BlockedExternal {
		return false, status
	}
	keeper := "the " + roleSaid(record.Keeper)
	if out := unanswered(outcomeOf(res.Steps[steps:], status), res.Findings[before:]); out.Machine() {
		// Its agent failed, or its answer did not read: no judgement
		// came, never read as one. Nothing moves; the next event or
		// reconcile weighs it again.
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "warn", Where: where,
			Message: fmt.Sprintf("%s's run weighing it decided nothing (%s): nothing moved, the line weighs it again at its next run", keeper, oneLine(out.Said))})
		return false, verdict.BlockedExternal
	}
	if status != verdict.Pass {
		why := fmt.Sprintf("%s; %s's run weighing it ended %s: a person does", st.judge, keeper, status)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-blocked", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		st.write.Record = blocking(st.write.Record, st.from.Name, why, commentsOf(f, st.write.Issue), clock())
		st.write.Blocked = why
		return false, verdict.Pass
	}
	to, said := "", false
	for _, x := range slices.Backward(res.Findings[before:]) {
		if x.Where == where && x.Rule == "done" {
			if to, said = record.GuardRead(x.Message, st.write.Issue); said {
				break
			}
		}
	}
	switch {
	case !said:
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
			Message: fmt.Sprintf("%s said nothing on it at its guard: it goes on, the %s runs", keeper, st.role)})
		return true, status
	case to == "" || to == st.from.Name:
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
			Message: fmt.Sprintf("%s weighed it and sends it on: the %s runs", keeper, st.role)})
		return true, status
	case to == BlockedState:
		why := fmt.Sprintf("%s; %s weighed it: a person settles it, its comment says why", st.judge, keeper)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
			Message: fmt.Sprintf("%s weighed it and moved it to %s, for a person: the %s does not run", keeper, BlockedState, st.role)})
		st.write.Record = blocking(st.write.Record, st.from.Name, why, commentsOf(f, st.write.Issue), clock())
		st.write.Blocked = why
		return false, status
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
		Message: fmt.Sprintf("%s weighed it and moved it to %s: the %s does not run", keeper, to, st.role)})
	return false, status
}
