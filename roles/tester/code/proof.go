package tester

// A proof kind, not always a new test (ADR-0059, decision 4): for a flaky
// test to make reliable, a refactor or a docs change, the tester records
// the kind of proof and its reason on the issue, and the issue moves on
// with no Draft; the developer accepts it in place of one. "No test
// possible" goes back to the product owner.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/record"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// proofOf reads the kind a note names, and its reason, the last one so:
// asked again, the answer is laid over the one refused, whose note stays
// first; false when no note names one.
func proofOf(notes []string) (record.Proof, bool) {
	for _, n := range slices.Backward(notes) {
		if p, ok := record.ProofNote(n); ok {
			return p, true
		}
	}
	return record.Proof{}, false
}

// proved ends a run whose agent wrote no test and named a kind instead:
// recorded on the issue, and the issue moved on — to the state after its
// own, for none too: no acceptance test applies, the developer goes on.
func proved(runDir, repo string, t task, intents []intent.Intention, p record.Proof) int {
	return recorded(runDir, repo, t, intents, p, false)
}

// askOwner ends a run whose feature's tests all pass on the base, the
// tester's note saying the base already does it: never handed on as
// passed, the product owner asked "already true today?" in the tester's
// words, to pick a proof or rewrite the scenarios (sent back unchanged,
// Blocked, #815). Its green tests are dropped, never pushed: routed,
// they would open a merge request that is no Draft.
func askOwner(runDir, repo string, t task, intents []intent.Intention, reason string) int {
	intents = slices.DeleteFunc(slices.Clone(intents), func(i intent.Intention) bool { return i.Kind == "patch" })
	return recorded(runDir, repo, t, intents, record.Proof{Kind: record.KindNone, Reason: reason}, true)
}

// recorded records p on the issue and moves it: on, or, owner, back to
// the product owner's state.
func recorded(runDir, repo string, t task, intents []intent.Intention, p record.Proof, owner bool) int {
	where := fmt.Sprintf("#%d", t.Issue)
	if p.Reason == "" {
		return write(runDir, verdict.Verdict{Status: verdict.Block, Summary: "a proof kind with no reason",
			Findings: []verdict.Finding{{Rule: "proof-reason-missing", Where: where, Message: "the note names the kind `" + p.Kind + "` and no reason: each kind says why no new test fits"}}})
	}
	if p.Kind != record.KindNone && record.ProofKinds[p.Kind] == "" {
		kinds := fmt.Sprintf("%s, %s, %s or %s", record.KindFlaky, record.KindSuite, record.KindDocs, record.KindNone)
		if !toldOf(runDir, "proof-kind-unknown") {
			// Asked again once, the kinds listed: a slip of a kind's name
			// (flaky-n-of-n) never loses its runs unsaid.
			return write(runDir, verdict.Verdict{Status: verdict.Block, Summary: "an unknown proof kind", Again: true,
				Findings: []verdict.Finding{{Rule: "proof-kind-unknown", Where: where,
					Message: fmt.Sprintf("`%s` is none of the engine's proof kinds: %s; name one, or say it again in your words: it is then recorded as %s, your words kept whole", p.Kind, kinds, record.KindNone)}}})
		}
		// Said again: the tester's to name, recorded as none, its words
		// kept whole, its kind's name with them.
		p = record.Proof{Kind: record.KindNone, Reason: p.Kind + ": " + p.Reason}
	}
	if p.Kind == record.KindFlaky && !record.TestName.MatchString(p.Test) {
		msg := "the note names no test (`test: <name>`): the developer's proof runs it N times"
		if p.Test != "" {
			msg = "the test `" + p.Test + "` is no name a test command takes: letters, digits and `_ . / : -`"
		}
		return write(runDir, verdict.Verdict{Status: verdict.Block, Summary: "a flaky-n-of-n proof with no test to run",
			Findings: []verdict.Finding{{Rule: "proof-test-missing", Where: where, Message: msg}}})
	}
	if why := bugProof(t, p); why != "" {
		if !toldOf(runDir, "bug-proof-new-tests") {
			// Asked again once: it writes that test, or says none is possible.
			return refusePost(runDir, t.Issue, verdict.Verdict{Status: verdict.Block, Summary: "a bug proven with no test red on the base", Again: true,
				Findings: []verdict.Finding{{Rule: "bug-proof-new-tests", Where: where, Message: why}}})
		}
		// Said again: no new test fits, in the tester's words, recorded as
		// none, never as that kind (ADR-0060), its name kept with them.
		p = record.Proof{Kind: record.KindNone, Reason: p.Kind + ": " + p.Reason}
	}
	line, err := routing.Load(repo)
	if err != nil {
		return fail(err)
	}
	// Moved only from the tester's own state: an issue labelled ready by
	// hand keeps it, the kind recorded all the same for the developer.
	s, ok := line.StateOf(t.Labels)
	ours := ok && s.Role == "tester" && s.Next != ""
	to, did, rule := s.Next, "records the proof of this issue: "+p.Kind+", no new test", "proof-recorded"
	next := "it is " + s.Next + ": whoever builds it proves it so, " + record.ProofKinds[p.Kind]
	if !ours {
		to, next = "", "whoever builds it proves it so, "+record.ProofKinds[p.Kind]+"; its state kept, not the tester's"
	}
	if p.Kind == record.KindNone && owner {
		p.Body = t.Body       // the body it read: sent again unchanged, Blocked (#815)
		p.Retried = t.Retried // after a retest: no second one (#1053)
		to, did, rule = "", "asks the product owner whether this issue is already true today", "already-true-asked"
		for _, o := range line.States {
			if o.Role == "product-owner" {
				to = o.Name
			}
		}
		if to == "" {
			return write(runDir, verdict.Verdict{Status: verdict.Block, Summary: "already true today, and no state of the product owner's to ask it in",
				Findings: []verdict.Finding{{Rule: "no-product-owner-state", Where: where,
					Message: "the routing's states name none the product owner's: the issue keeps its state; add one, or have a person settle it"}}})
		}
		next = "back to the product owner (" + to + "): it picks a proof kind, such as existing-suite, or rewrites the scenarios so a test fails today; a person of the project may name one in a comment, `proof: <kind> — why`"
	} else if p.Kind == record.KindNone {
		// No acceptance test applies: handed over to the developer, who
		// builds it with no frozen test (#1941). The record takes no body:
		// it is no word sent back to the product owner.
		did, rule = "finds that no acceptance test applies to this issue", "no-test-applies"
		next = "it goes on to the developer, who builds it with no frozen test; its pull request says no acceptance test applied"
		// Guards declared, tests already there for a scenario kept as
		// today: named, never "no frozen test" beside them (#2486).
		covers, _ := coversOf(intents)
		if guards, _ := guardsOf(covers); len(guards) > 0 {
			next = "it goes on to the developer, who builds against the guards already in the project, its tests of the scenarios kept as today: " +
				devmark.InertText(strings.Join(guards, ", ")) + "; no new acceptance test applied"
		}
	}
	var move []intent.Intention
	if to != "" {
		add, remove, err := line.Move(to)
		if err != nil {
			return fail(err)
		}
		remove = slices.DeleteFunc(remove, func(l string) bool { return !slices.Contains(t.Labels, l) })
		move = []intent.Intention{{Kind: "label", Value: map[string]any{"issue": t.Issue, "add": add, "remove": remove}}}
	}
	// The record, none too: the developer reads it.
	data, _ := json.Marshal(p)
	body := record.Said("The tester", did, p.Reason, next) + "\n<!-- workline:" + record.ProofMark + string(data) + " -->"
	intents = append(append(slices.DeleteFunc(intents, func(i intent.Intention) bool { return i.Kind == "note" }), move...),
		intent.Intention{Kind: "comment", Value: map[string]any{"issue": t.Issue, "sticky": "issue", "body": body}})
	if err := intent.Write(filepath.Join(runDir, "out", "intentions.yaml"), intents); err != nil {
		return fail(err)
	}
	summary := fmt.Sprintf("no new test: %s; the issue moves to %s", p.Kind, to)
	if to == "" {
		summary = fmt.Sprintf("no new test: %s, recorded; the issue's state kept", p.Kind)
	}
	return write(runDir, verdict.Verdict{Status: verdict.Pass, Summary: summary,
		Findings: []verdict.Finding{{Rule: rule, Level: "info", Where: where, Message: p.Kind + ": " + p.Reason}}})
}

// sentBack ends pre with no agent on an issue sent to its tests again as
// it stood when the tester found no test possible, no proof picked (#815):
// a second "no test possible" would send it back to refine, to be readied
// again unchanged. It goes to Blocked once, said on it, the record kept;
// false when the issue is not so.
func sentBack(runDir, repo string, is forge.Issue, comments []string) (int, bool) {
	p, ok := record.SentBackUnchanged(is, comments, "product-owner")
	if !ok {
		return 0, false
	}
	line, err := routing.Load(repo)
	if err != nil {
		return fail(err), true
	}
	add, remove := []string{record.LabelBlocked}, []string{record.LabelReady, record.LabelNeedsTests, record.LabelToRefine}
	if ad, rm, err := line.Move(BlockedState); err == nil {
		add, remove = ad, rm
	}
	remove = slices.DeleteFunc(remove, func(l string) bool { return !slices.Contains(is.Labels, l) })
	why := "it came back to its tests as it stood when the tester found no test possible, and no proof was picked; " +
		"written again, the tests would send it back to refine, and refine to its tests. The tester said: " + p.Reason
	data, _ := json.Marshal(p)
	body := record.Said("The tester", "leaves this issue blocked", why,
		"a person of the project names its proof in a comment, `proof: <kind> — why`, or edits its "+worktext.Name(worktext.Validation)+
			" so a test checks it, then takes "+record.LabelBlocked+" off") +
		"\n<!-- workline:" + record.ProofMark + string(data) + " -->"
	intents := []intent.Intention{
		{Kind: "label", Value: map[string]any{"issue": is.ID, "add": add, "remove": remove}},
		{Kind: "comment", Value: map[string]any{"issue": is.ID, "sticky": "issue", "body": body}},
	}
	if err := intent.Write(filepath.Join(runDir, "in", "fallback.yaml"), intents); err != nil {
		return fail(err), true
	}
	v := verdict.Verdict{Status: verdict.Pass, Summary: "sent to its tests again unchanged after no test possible: blocked",
		Findings: []verdict.Finding{{Rule: "sent-back-unchanged", Level: "warn", Where: fmt.Sprintf("#%d", is.ID), Message: why}}}
	if data, err = json.Marshal(v); err != nil {
		return fail(err), true
	}
	if err := os.WriteFile(filepath.Join(runDir, "in", saidFile), data, 0o644); err != nil {
		return fail(err), true
	}
	return 0, true
}
