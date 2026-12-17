package states

// A count or a clock opens a judgement, never an act on its own (the
// owner's decision of 2026-12-16): where a state is at its WIP number,
// an issue is past its state's age, a bug's reporter gave no way to
// reproduce it within the delay, or a claim's pull request was spent on
// its body, the line acts on no number. It wakes the product owner on
// the issue, the question told (inputname.WeighInput), once for what
// crossed (Weigh.Key); its `weigh` act answers: go, wait, or a person
// decides, its reason said. The line acts on that answer at the issue's
// next step. Where no product owner reads it, or its run gave no answer,
// the issue stays as it is, said: nothing is done on the number alone.
// A run of it that failed answered nothing: asked again after the
// back-off, within the error budget, then a person decides.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
	"github.com/JN0V/workline/internal/runner"
)

// Weigh is the product owner's judgement the line asked on an issue: Key
// what crossed, which a new crossing changes; Asked when; Answer one of
// WeighGo, WeighWait, WeighPerson, "" while none is given; Why its
// reason, as its agent wrote it; Errors the machine errors of the runs
// asked on Key that answered nothing, counted as a step's are.
type Weigh struct {
	Key    string  `json:"key"`
	Asked  string  `json:"asked"`
	Answer string  `json:"answer,omitempty"`
	Why    string  `json:"why,omitempty"`
	Errors *Errors `json:"errors,omitempty"`
}

// The answers of a `weigh` act, as the product owner's finding names
// them (weighed-<answer>): what crossed goes on, the issue waits as it
// is, or a person decides.
const (
	WeighGo     = "go"
	WeighWait   = "wait"
	WeighPerson = "person"
)

// weighedRule is the product owner's finding answering the line's
// question on an issue, its answer after it, its reason the message.
const weighedRule = "weighed-"

// weighFacts is what crossed on an issue, for the product owner to
// weigh: the key it is asked once on, the question told its agent, and
// what the line says of the issue meanwhile.
type weighFacts struct {
	key      string
	question string
	crossed  string
	// inputs: what else the step gives the product owner's run, besides
	// the question (inputname.CountInput).
	inputs map[string]string
}

// weighOn is the product owner's answer on what crossed on issue id, as
// its record keeps it; else the step asking it — nil when it was asked
// on that already and gave no answer, its run failing within the
// back-off, or no product owner reads it here, each said. Its runs
// failed past the error budget: a person's, its Errors kept. rec: the
// record as read, kept by the step asking (the issue's own step stays
// due); s: the state it is in.
func weighOn(res *Result, cfg *routing.Config, rec Record, had bool, s routing.State, id int, body string, w weighFacts) (*Weigh, *stateStep) {
	where := fmt.Sprintf("#%d", id)
	var errs *Errors
	if was := rec.Weigh; was != nil && was.Key == w.key {
		switch {
		case was.Answer != "":
			return was, nil
		case was.Errors == nil:
			res.Findings = append(res.Findings, verdict.Finding{Rule: "weigh-unanswered", Level: "info", Where: where,
				Message: fmt.Sprintf("%s; the product owner, asked on %s, gave no answer: it stays as it is, nothing done on the number alone", w.crossed, record.Day(was.Asked))})
			return nil, nil
		}
		// Its run failed, which answered nothing (ADR-0063, I3): asked
		// again after the back-off, within the budget, then a person's.
		errs = was.Errors
		again, until, spent := errs.retry(clock().UTC())
		switch {
		case spent != "" && errs.Kind == "answer":
			// The general text asks a person to rewrite the issue's body:
			// a weighing's is its own, said by personWhy.
			return &Weigh{Key: was.Key, Asked: was.Asked, Answer: WeighPerson, Errors: errs,
				Why: fmt.Sprintf("%d tries (%s): %s", errs.By[errs.Kind], errs.Kind, errs.Said)}, nil
		case spent != "":
			return &Weigh{Key: was.Key, Asked: was.Asked, Answer: WeighPerson, Why: spent, Errors: errs}, nil
		case !again:
			res.Findings = append(res.Findings, verdict.Finding{Rule: "state-waits", Level: "info", Where: where,
				Message: fmt.Sprintf("%s; the %s's last run on it failed (%s): asked again from %s", w.crossed, roleSaid(record.Keeper), errs.Kind, until.UTC().Format("2006-01-02 15:04 UTC"))})
			res.Waiting = append(res.Waiting, id) // an error backoff pending: the heartbeat goes on
			return nil, nil
		}
		res.Findings = append(res.Findings, weighRetry(where, errs))
	}
	if !slices.Contains(cfg.Events[IssueEvent], record.Keeper) {
		res.Findings = append(res.Findings, verdict.Finding{Rule: "weigh-unasked", Level: "info", Where: where,
			Message: fmt.Sprintf("%s; the project does not route the %s on issue, who would weigh it: it stays as it is, nothing done on the number alone; a person decides", w.crossed, roleSaid(record.Keeper))})
		return nil, nil
	}
	next := rec
	if !had {
		next = Record{State: s.Name, Body: bodyHash(body), V: recordV}
	}
	next.Weigh = &Weigh{Key: w.key, Asked: clock().UTC().Format(time.RFC3339), Errors: errs}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-weigh", Level: "info", Where: where,
		Message: w.crossed + "; the " + roleSaid(record.Keeper) + " weighs it"})
	inputs := map[string]string{inputname.WeighInput: w.question}
	maps.Copy(inputs, w.inputs)
	if errs != nil {
		inputs[inputname.FailedInput] = errs.Said
	}
	return nil, &stateStep{role: record.Keeper, write: StateWrite{Issue: id, Record: next}, rec: rec, from: s,
		inputs: inputs, weigh: true}
}

// weighRetry is the finding saying the question, its run having failed
// with errs, is asked again on where.
func weighRetry(where string, errs *Errors) verdict.Finding {
	return verdict.Finding{Rule: "state-retry", Level: "info", Where: where,
		Message: fmt.Sprintf("the %s's last run on it failed (%s): asked again, try %d of %d", roleSaid(record.Keeper), errs.Kind, errs.By[errs.Kind], ErrorBudget)}
}

// leftOut says whether role is among the steps --input skip leaves out
// of the run of o.
func leftOut(o runner.Options, role string) bool {
	return o.Inputs[SkipInput] != "" && slices.Contains(strings.Split(o.Inputs[SkipInput], ","), role)
}

// weighSkipped says on the issue of ask, the step asking the product
// owner to weigh, that it is left out of this run by --input skip, so
// not asked: its question unsaid, nor asked again after a failed run,
// the issue stays as it is, as with no product owner routed.
func weighSkipped(res *Result, ask *stateStep) {
	where := fmt.Sprintf("#%d", ask.write.Issue)
	if w := ask.write.Record.Weigh; w != nil && w.Errors != nil {
		retry := weighRetry(where, w.Errors)
		if i := slices.IndexFunc(res.Findings, func(f verdict.Finding) bool {
			return f.Rule == retry.Rule && f.Where == where && f.Message == retry.Message
		}); i >= 0 {
			res.Findings = slices.Delete(res.Findings, i, i+1)
		}
	}
	for i, f := range slices.Backward(res.Findings) {
		if f.Rule == "state-weigh" && f.Where == where {
			crossed := strings.TrimSuffix(f.Message, "; the "+roleSaid(record.Keeper)+" weighs it")
			res.Findings[i] = verdict.Finding{Rule: "weigh-unasked", Level: "info", Where: where,
				Message: fmt.Sprintf("%s; the %s is left out by --input %s, who would weigh it: it stays as it is, nothing done on the number alone", crossed, roleSaid(record.Keeper), SkipInput)}
			return
		}
	}
}

// weighAnswer reads the product owner's answer on issue id in its run's
// findings: its kind and reason; "" when it gave none.
func weighAnswer(steps []Step, id int) (answer, why string) {
	where := fmt.Sprintf("#%d", id)
	for _, st := range steps {
		if st.Result == nil {
			continue
		}
		for _, f := range st.Result.Findings {
			if a, ok := strings.CutPrefix(f.Rule, weighedRule); ok && f.Where == where {
				answer, why = a, f.Message
			}
		}
	}
	return answer, why
}

// weighed keeps the product owner's answer to the line's question in
// the record st writes, said; none given, said too: the issue stays as
// it is. Its run, out, a machine error answered nothing: its error
// counted with the question's, said, which is asked again after the
// back-off, within the budget.
func weighed(res *Result, st *stateStep, steps []Step, out verdict.Outcome) {
	w := st.write.Record.Weigh
	if w == nil {
		return
	}
	where := fmt.Sprintf("#%d", st.write.Issue)
	if out.Machine() {
		w.Errors, st.write.FailedWeigh = w.Errors.with(out, clock().UTC()), true
		next := "asked again after the back-off"
		if last, err := time.Parse(time.RFC3339, w.Errors.Last); err == nil {
			if _, _, spent := w.Errors.retry(last.Add(ErrorBackoff)); spent != "" {
				next = "its tries are spent: a person decides at the next run"
			}
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "weigh-failed", Level: "warn", Where: where,
			Message: fmt.Sprintf("the %s's run on it failed (%s), which answered nothing: %s", roleSaid(record.Keeper), w.Errors.Kind, next)})
		return
	}
	w.Errors = nil // its run ran: an answer, or none given, is its word
	answer, why := weighAnswer(steps, st.write.Issue)
	switch answer {
	case WeighGo, WeighWait, WeighPerson:
		w.Answer, w.Why = answer, why
		res.Findings = append(res.Findings, verdict.Finding{Rule: "state-weighed", Level: "info", Where: where,
			Message: fmt.Sprintf("the %s weighed it: %s, %s", roleSaid(record.Keeper), answerSaid(answer), why)})
	default:
		res.Findings = append(res.Findings, verdict.Finding{Rule: "weigh-unanswered", Level: "info", Where: where,
			Message: fmt.Sprintf("the %s gave no answer on it: it stays as it is, nothing done on the number alone", roleSaid(record.Keeper))})
	}
}

// answerSaid is an answer as a person reads it.
func answerSaid(answer string) string {
	switch answer {
	case WeighGo:
		return "it goes on"
	case WeighWait:
		return "it waits"
	}
	return "a person decides"
}

// personWhy is the reason a block for a person the product owner judged
// says: what crossed, and its word.
func personWhy(crossed string, w *Weigh) string {
	if w.Errors != nil {
		// No word of it: its runs failed past the budget.
		did := "failed"
		if w.Errors.Kind == "answer" {
			did = "gave no answer the line could read"
		}
		return fmt.Sprintf("%s; the %s's runs on it %s, so a person decides: %s", crossed, roleSaid(record.Keeper), did, w.Why)
	}
	return fmt.Sprintf("%s; the %s judged a person decides: %s", crossed, roleSaid(record.Keeper), strings.TrimSuffix(strings.TrimSpace(w.Why), "."))
}

// judgedWhy is what crossed and the product owner's word on it.
func judgedWhy(crossed string, w *Weigh) string {
	return fmt.Sprintf("%s; the %s judged %s: %s", crossed, roleSaid(record.Keeper), answerSaid(w.Answer), strings.TrimSuffix(strings.TrimSpace(w.Why), "."))
}

// weighAsk is the end of every question the line puts: how to answer.
func weighAsk(goes, waits string) string {
	return fmt.Sprintf("Weigh it, then answer with one `weigh` on this issue, its `why` one plain line: `go: true` when %s; `go: false` when %s; `person: true` only when a person must decide, your reason saying why. No number decides it alone: what the issue holds, what is around it, does.", goes, waits)
}
