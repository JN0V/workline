package states

// A count far past is asked of who set it, and answered: a run on an
// issue that passed a count far writes it in its out/ (count.AskedFile);
// the line keeps it in the issue's record (Record.Count) and asks the
// product owner once, through its `weigh` act, keyed by the count and
// the value it was set to (count.Asked.Key): was the target misread, or
// the count wrong? It answers by its own acts in the same run (a Scope
// narrowed or a new estimate, `refine`; a `split`) and one `weigh`: it
// fits, or its estimate was wrong, `go`; the target was misread, `wait`,
// the developer's next round bringing the change to it; either said on
// the issue, and on its pull request when one is open, with no agent,
// the question dropped; a person decides, both reasons on the issue.
// Where no product owner reads it, the overrun is said for the person
// who labels. Nothing else waits on the question: the issue's own
// steps, and the other issues, go on.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/count"
	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// overrunsRead keeps in st's record the first count its runs, steps,
// passed far, said: asked at the issue's next step. One asked already on
// the same count, set to the same value, is not asked again, whatever
// value its run counted; a list that does not read is
// said, nothing asked.
func overrunsRead(res *Result, st *stateStep, steps []Step) {
	where := fmt.Sprintf("#%d", st.write.Issue)
	for _, s := range steps {
		if s.Result == nil || s.Result.RunDir == "" {
			continue
		}
		asked, err := count.AskedIn(filepath.Join(s.Result.RunDir, "out"))
		if err != nil {
			res.Findings = append(res.Findings, verdict.Finding{Rule: "count-unread", Level: "warn", Where: where,
				Message: fmt.Sprintf("the %s's run passed a count far, and its list does not read: %v; nothing asked", roleSaid(s.Name), err)})
			continue
		}
		for _, a := range asked {
			if w := st.write.Record.Weigh; w != nil && w.Key == a.Key() || slices.Contains(st.write.Record.CountsAnswered, a.Key()) {
				continue // asked on that count already
			}
			st.write.Record.Count = &a
			res.Findings = append(res.Findings, verdict.Finding{Rule: "count-far-past", Level: "info", Where: where,
				Message: overrunSaid(a) + "; asked of the " + roleSaid(record.Keeper) + " at the issue's next step, nothing else waits on it"})
			return
		}
	}
}

// overrunSaid is the count a asked on, as the line says it: its
// sentence, who set it, and the agent's own guess.
func overrunSaid(a count.Asked) string {
	said := a.Said()
	if a.Why != "" {
		said += "; its agent's guess: " + strings.TrimSuffix(a.Why, ".")
	}
	return said
}

// overrunStep asks the product owner on the count far past that rec,
// issue is's record as read, holds, or acts on its answer: its step, or
// the record to write, and done when that is the issue's this run: an
// answer, said with no agent (StateWrite.Answered), or a block for a
// person. Not done: no question, none answered yet, or no product owner
// to ask: the issue's own step goes on. s: its state; mr, its open pull
// request, 0 for none; comments, the issue's.
func overrunStep(res *Result, cfg *routing.Config, rec Record, had bool, s routing.State, is forge.Issue, mr int, comments []string) (*stateStep, *StateWrite, bool) {
	a := rec.Count
	if a == nil {
		return nil, nil, false
	}
	where, crossed := fmt.Sprintf("#%d", is.ID), overrunSaid(*a)
	scope := worktext.Name(worktext.Scope)
	question := fmt.Sprintf("The line asks you on #%d: %s. Whoever set the count is asked: was the target misread, or the count wrong? "+
		"Read the issue, its pull request and the agent's guess. A target misread: `refine` its %s to the target, named; "+
		"a wrong estimate: `refine` its %[3]s with the new one, its number alone, so that its pull request goes on as it is, or `split` it. "+
		"An answer that would change its %s or its %s, or two roles that still disagree, is a person's. ",
		is.ID, crossed, scope, worktext.Name(worktext.Need), worktext.Name(worktext.Validation)) +
		weighAsk("the size fits, or the estimate was wrong and you wrote the new one or the split: your reason is said on the issue and on its pull request, and nothing waits on it",
			"the target was misread and you narrowed its "+scope+": the developer's next round brings the change to it")
	w, ask := weighOn(res, cfg, rec, had, s, is.ID, is.Body, weighFacts{key: a.Key(), crossed: crossed, question: question,
		inputs: map[string]string{inputname.CountInput: a.Name}})
	switch {
	case ask != nil:
		return ask, nil, true
	case w == nil:
		return nil, nil, false // said: nothing waits on it
	case w.Answer == WeighPerson:
		why := personWhy(crossed, w)
		res.Findings = append(res.Findings, verdict.Finding{Rule: "count-weighed", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
		now := answered(rec)
		return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, comments, clock()), Blocked: why}, true
	}
	// It fits, its estimate re-planned, or its target misread (`wait`):
	// final, said once, the question dropped; the issue's own step, a
	// round on a Scope narrowed, at its next run.
	why := judgedWhy(crossed, w)
	res.Findings = append(res.Findings, verdict.Finding{Rule: "count-weighed", Level: "info", Where: where, Message: why})
	return nil, &StateWrite{Issue: is.ID, Record: answered(rec), Answered: why, MergeRequest: mr}, true
}

// answeredNext is what comes after the product owner's answer on a
// count, as w writes it: the issue goes on; its target narrowed
// (`wait`), the developer's next round on its pull request, or the
// issue's next step with none, brings the change to it.
func answeredNext(w StateWrite) string {
	switch wait := w.Record.Weigh != nil && w.Record.Weigh.Answer == WeighWait; {
	case wait && w.MergeRequest > 0:
		return fmt.Sprintf("the developer's next round on its pull request #%d brings the change to its %s as narrowed", w.MergeRequest, worktext.Name(worktext.Scope))
	case wait:
		return "its next step reads its " + worktext.Name(worktext.Scope) + " as narrowed"
	case w.MergeRequest > 0:
		return fmt.Sprintf("its pull request #%d goes on: nothing waits on the count", w.MergeRequest)
	}
	return "its steps go on: nothing waits on the count"
}

// answered is rec once the product owner's answer on its count is acted
// on: the question dropped, its key kept, never asked again.
func answered(rec Record) Record {
	if !slices.Contains(rec.CountsAnswered, rec.Count.Key()) {
		rec.CountsAnswered = append(slices.Clone(rec.CountsAnswered), rec.Count.Key())
	}
	rec.Count = nil
	return rec
}
