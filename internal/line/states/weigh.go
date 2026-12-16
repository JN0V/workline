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

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JN0V/workline/internal/base/inputname"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// Weigh is the product owner's judgement the line asked on an issue: Key
// what crossed, which a new crossing changes; Asked when; Answer one of
// WeighGo, WeighWait, WeighPerson, "" while none is given; Why its
// reason, as its agent wrote it.
type Weigh struct {
	Key    string `json:"key"`
	Asked  string `json:"asked"`
	Answer string `json:"answer,omitempty"`
	Why    string `json:"why,omitempty"`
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
}

// weighOn is the product owner's answer on what crossed on issue id, as
// its record keeps it; else the step asking it — nil when it was asked
// on that already and gave no answer, or no product owner reads it here,
// both said. rec: the record as read, kept by the step asking (the
// issue's own step stays due); s: the state it is in.
func weighOn(res *Result, cfg *routing.Config, rec Record, had bool, s routing.State, id int, body string, w weighFacts) (*Weigh, *stateStep) {
	where := fmt.Sprintf("#%d", id)
	if rec.Weigh != nil && rec.Weigh.Key == w.key {
		if rec.Weigh.Answer != "" {
			return rec.Weigh, nil
		}
		res.Findings = append(res.Findings, verdict.Finding{Rule: "weigh-unanswered", Level: "info", Where: where,
			Message: fmt.Sprintf("%s; the product owner, asked on %s, gave no answer: it stays as it is, nothing done on the number alone", w.crossed, record.Day(rec.Weigh.Asked))})
		return nil, nil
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
	next.Weigh = &Weigh{Key: w.key, Asked: clock().UTC().Format(time.RFC3339)}
	res.Findings = append(res.Findings, verdict.Finding{Rule: "state-weigh", Level: "info", Where: where,
		Message: w.crossed + "; the " + roleSaid(record.Keeper) + " weighs it"})
	return nil, &stateStep{role: record.Keeper, write: StateWrite{Issue: id, Record: next}, rec: rec, from: s,
		inputs: map[string]string{inputname.WeighInput: w.question}, weigh: true}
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
// it is.
func weighed(res *Result, st *stateStep, steps []Step) {
	w := st.write.Record.Weigh
	if w == nil {
		return
	}
	where := fmt.Sprintf("#%d", st.write.Issue)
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
