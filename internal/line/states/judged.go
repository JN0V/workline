package states

// A loop's guard judged (max-hops): its number stays, said each time it
// is reached; what happens at it is the product owner's judgement, a
// person only when that judgement names one. Woken first on the issue in
// its state, told the count, it weighs the issue's history and answers
// with the acts of a blocked issue read again (record.GuardSaid): on, in
// its state, whose role runs then in the same step; to refine, another
// course; or to Blocked, for a person. The product owner's own state,
// refine, is weighed in its own run, told the same, its Blocked read
// back the same (refineJudged). With no agent, its
// run ended other than pass, or passed with no judgement on the issue,
// none came: Blocked, for a person, said. Its agent failed or its answer unread: nothing moves,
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
// its guard: the product owner's run has no agent, none given, set by
// the project nor by the person (runner.AgentOf). Said; false when one
// can come.
func unjudged(res *Result, f forge.Forge, o runner.Options, st *stateStep) bool {
	if ai := runner.AgentOf(o); ai != "" && ai != "none" {
		return false
	}
	why := st.judge + "; no agent weighs it (`none`, or none set): a person does"
	blockAtGuard(res, f, st, why)
	return true
}

// blockAtGuard moves st's issue to Blocked at its guard, no judgement
// come, for a person: why said.
func blockAtGuard(res *Result, f forge.Forge, st *stateStep, why string) {
	res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-blocked", Level: "warn", Where: fmt.Sprintf("#%d", st.write.Issue), Message: why + ": moved to " + BlockedState})
	st.write.Record = blocking(st.write.Record, st.from.Name, why, commentsOf(f, st.write.Issue), clock())
	st.write.Blocked = why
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
// judgement came, nothing moves. Its run passed with no judgement on the
// issue (none answered, or its acts refused): never read as one, Blocked
// for a person, said.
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
		blockAtGuard(res, f, st, why)
		return false, verdict.Pass
	}
	to, said := guardOf(res.Findings[before:], st.write.Issue)
	switch {
	case !said:
		why := fmt.Sprintf("%s; %s's run weighing it gave no judgement on it, none answered or its answer refused: a person does", st.judge, keeper)
		blockAtGuard(res, f, st, why)
		return false, status
	case to == "" || to == st.from.Name:
		res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
			Message: fmt.Sprintf("%s weighed it and sends it on: the %s runs", keeper, st.role)})
		return true, status
	case to == BlockedState:
		judgedBlocked(res, f, st, fmt.Sprintf("%s weighed it and moved it to %s, for a person: the %s does not run", keeper, BlockedState, st.role))
		return false, status
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: where,
		Message: fmt.Sprintf("%s weighed it and moved it to %s: the %s does not run", keeper, to, st.role)})
	return false, status
}

// guardOf reads, in findings, the product owner's judgement done at the
// guard on issue id (record.GuardRead): to, the state it moved it to;
// said false when none.
func guardOf(findings []verdict.Finding, id int) (to string, said bool) {
	where := fmt.Sprintf("#%d", id)
	for _, x := range slices.Backward(findings) {
		if x.Where == where && x.Rule == "done" {
			if to, said = record.GuardRead(x.Message, id); said {
				return to, said
			}
		}
	}
	return "", false
}

// judgedBlocked keeps st's issue Blocked, the product owner's judgement
// at its guard naming a person: the line's record says from where and
// why, and the person is called. said: what the line says of it.
func judgedBlocked(res *Result, f forge.Forge, st *stateStep, said string) {
	why := fmt.Sprintf("%s; the %s weighed it: a person settles it, its comment says why", st.judge, roleSaid(record.Keeper))
	res.Findings = append(res.Findings, verdict.Finding{Rule: "hops-judged", Level: "info", Where: fmt.Sprintf("#%d", st.write.Issue), Message: said})
	st.write.Record = blocking(st.write.Record, st.from.Name, why, commentsOf(f, st.write.Issue), clock())
	st.write.Blocked = why
}

// refineJudged reads the product owner's judgement in its own run in
// refine, at its guard (findings, that run's): Blocked for a person, as
// hopsJudged keeps it; its refine of the issue, or its unblock to
// refine, the step's own course, kept as its run left it.
func refineJudged(res *Result, f forge.Forge, st *stateStep, findings []verdict.Finding) {
	if to, said := guardOf(findings, st.write.Issue); said && to == BlockedState {
		judgedBlocked(res, f, st, fmt.Sprintf("the %s weighed it in its own run and moved it to %s, for a person", roleSaid(record.Keeper), BlockedState))
	}
}
