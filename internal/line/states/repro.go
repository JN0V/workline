package states

// A bug not reproduced (ADR-0060, decision 4): the tester's tests of a
// bug passed on the base, so it put workline:needs-repro on it and asked
// its reporter how to reproduce it. The line reads it with no agent:
//
//   - its body edited since the tester's run: the tester reads it again;
//   - a person's answer after the mark: back to refine, the mark off, for
//     the product owner to fold the answer into its steps;
//   - no answer past the product owner's delay (acts.ask.wait), counted
//     from when the forge says the mark was put on: the product owner
//     weighs it (weigh.go) — back to refine, where it rewrites its steps
//     from what is known; waiting longer; or Blocked for a person, its
//     reason "not reproduced", the mark off (ADR-0059). Never on the
//     delay alone, never another kind;
//   - else it waits, said.

import (
	"fmt"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// repro reads a bug in the tester's state marked workline:needs-repro:
// a write moving it — to Blocked, or back to refine —, the step asking
// the product owner to weigh it past the delay, or nothing while it
// waits; held false when its body changed since the tester's run, the
// step then due as any.
func repro(res *Result, cfg *routing.Config, b forge.Backlog, t *tally, s routing.State, is forge.Issue, rec Record, had bool, labeled string, notes []forge.Note) (*stateStep, *StateWrite, bool, error) {
	where := fmt.Sprintf("#%d", is.ID)
	if had && rec.State == s.Name && rec.Body != bodyHash(is.Body) {
		return nil, nil, false, nil // its steps edited: the tester writes its tests again
	}
	now := Record{State: s.Name, Body: bodyHash(is.Body), Labeled: labeled, Hops: rec.Hops, Judged: rec.Judged, Reached: rec.Reached, Spent: rec.Spent, Counted: rec.Counted, Sized: rec.Sized, Last: rec.Last}
	trail, err := b.Trail(is.ID, record.LabelNeedsRepro)
	if err != nil {
		return nil, nil, false, err
	}
	since, known := labeledAt(trail.Labeled)
	if !known {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "repro-undated", Level: "info", Where: where,
			Message: fmt.Sprintf("its tests pass on the base, but the forge does not say when it got %s: it waits for its reporter", record.LabelNeedsRepro)})
		return nil, nil, true, nil
	}
	for _, n := range record.Counted(notes, is) {
		if at, ok := labeledAt(n.Created); ok && at.After(since) {
			why := fmt.Sprintf("@%s answered after the tester could not reproduce it: the product owner folds the answer into its steps, then readies it for its tests again", n.Author)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "repro-answered", Level: "info", Where: where, Message: why + ": back to refine"})
			return nil, &StateWrite{Issue: is.ID, Record: now, Repro: why, Off: []string{record.LabelNeedsRepro}}, true, nil
		}
	}
	w := t.askWait()
	if w.Passed(since, clock()) {
		// The delay is a sign: the product owner weighs what it means.
		crossed := fmt.Sprintf("its tests passed on the base, and its reporter gave no way to reproduce it in %s (acts.ask.wait)", w.Say())
		judged, ask := weighOn(res, cfg, rec, had, s, is.ID, is.Body, weighFacts{key: "repro:" + trail.Labeled, crossed: crossed,
			question: fmt.Sprintf("The line asks you on #%d, a bug: %s. The delay is a sign, not the verdict: what the issue and its comments say may be enough to rewrite its steps, or its reporter may still answer. ", is.ID, crossed) +
				weighAsk("it waits no longer: it goes back to refine, where you rewrite its steps to reproduce from what is known", "its reporter's answer is still worth waiting for: it stays, its tests written again once they answer")})
		switch {
		case ask != nil:
			return ask, nil, true, nil
		case judged == nil:
			return nil, nil, true, nil // said: it stays as it is
		case judged.Answer == WeighGo:
			why := judgedWhy(crossed, judged)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "repro-weighed", Level: "info", Where: where, Message: why + ": back to refine"})
			return nil, &StateWrite{Issue: is.ID, Record: now, Repro: why, Off: []string{record.LabelNeedsRepro}}, true, nil
		case judged.Answer == WeighPerson:
			why := record.NotReproduced + ": " + personWhy(crossed, judged)
			res.Findings = append(res.Findings, verdict.Finding{Rule: "not-reproduced", Level: "warn", Where: where, Message: why + ": moved to " + BlockedState})
			return nil, &StateWrite{Issue: is.ID, Record: blocking(now, s.Name, why, forge.Bodies(notes), clock()), Blocked: why, Off: []string{record.LabelNeedsRepro}}, true, nil
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "repro-waits", Level: "info", Where: where,
			Message: judgedWhy(crossed, judged) + ": it waits for its reporter"})
		return nil, nil, true, nil
	}
	until := "until it is answered (acts.ask.wait never)"
	if !w.Never {
		until = fmt.Sprintf("until %s (acts.ask.wait %s), then the product owner weighs it", since.Add(w.D).UTC().Format("2006-01-02 15:04 UTC"), w.Say())
	}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "repro-waits", Level: "info", Where: where,
		Message: "its tests pass on the base: it waits for its reporter " + until})
	return nil, nil, true, nil
}

// reproBody writes a bug's move back to refine, its reporter having
// answered — its state's labels and the mark off — and is the line's
// comment saying why.
func reproBody(f forge.Forge, cfg *routing.Config, t forge.Target, w StateWrite) (string, error) {
	add, remove, err := cfg.Move(refineState)
	if err != nil {
		return "", err
	}
	if err := f.Label(t, add, append(remove, w.Off...)); err != nil {
		return "", err
	}
	return record.Said("workline's line", "moves this bug back to refine", w.Repro,
		"the product owner reads the answer; its tests are written again once it is ready") + "\n\n" + recordMarker(w.Record), nil
}
