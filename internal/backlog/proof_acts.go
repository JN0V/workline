package backlog

import (
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// ProofWrong says what is wrong with a kind given in place of a Draft —
// no reason, a kind that is none of ProofKinds, a flaky test with no name
// a test command takes —, with its rule; "" when nothing is.
func ProofWrong(p record.Proof) (rule, why string) {
	switch {
	case strings.TrimSpace(p.Reason) == "":
		return "proof-reason-missing", "the kind `" + p.Kind + "` comes with no reason: each kind says why no new test fits"
	case record.ProofKinds[p.Kind] == "":
		return "proof-kind-unknown", "`" + p.Kind + "` is no proof kind: " + record.KindFlaky + ", " + record.KindSuite + " or " + record.KindDocs
	case p.Kind == record.KindFlaky && p.Test == "":
		return "proof-test-missing", "it names no test (`test: <name>`): the developer's proof runs it N times"
	case p.Kind == record.KindFlaky && !record.TestName.MatchString(p.Test):
		return "proof-test-missing", "the test `" + p.Test + "` is no name a test command takes: letters, digits and `_ . / : -`"
	}
	return "", ""
}

// checkProof checks the kind a ready picks: only where the tester's last
// word is "no test possible", the kind's reason given, a flaky test
// named; the pick then records which word it answers.
func (p *Plan) checkProof(f forge.Backlog, c *record.Proposal) (rule, why string) {
	if f == nil {
		return "proof-not-asked", "no forge to read the tester's word on it from"
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return "no-state", err.Error()
	}
	_, digest, ok := record.NoTest(comments)
	if !ok {
		return "proof-not-asked", "not moved to ready: a proof kind is the tester's to record; the product owner picks one only where the tester found no test possible — a ready alone sends it to its tests"
	}
	if rule, why := ProofWrong(*c.Proof); rule != "" {
		return rule, "not moved to ready: " + why
	}
	if c.Proof.By != "" {
		// A person's pick, read again from the forge: never the agent's
		// word that a person named it.
		notes, err := f.Notes(forge.Target{Kind: "issue", ID: c.Issue})
		if err != nil {
			return "no-state", err.Error()
		}
		if pp, ok := PersonsPick(notes); !ok || pp.By != c.Proof.By || pp.Kind != c.Proof.Kind {
			return "proof-not-a-persons", "not moved to ready: no comment of @" + c.Proof.By + " on it names the kind `" + c.Proof.Kind + "`"
		}
		c.Ticked = c.Proof.By
	}
	c.Proof.Answers = digest
	return "", ""
}

// checkNoTest checks a ready with no proof against the tester's word
// (#815): where it found no test possible for the body as it stands and no
// kind is picked, a ready alone would send the issue back to its tests
// unchanged, to be sent back again. It moves only once a refine of this
// run rewrites the body.
func (p *Plan) checkNoTest(f forge.Backlog, role string, is forge.Issue, c *record.Proposal) (rule, why string) {
	if f == nil {
		return "", ""
	}
	comments, err := f.Comments(forge.Target{Kind: "issue", ID: c.Issue})
	if err != nil {
		return "no-state", err.Error()
	}
	if c.Retest {
		return p.checkRetest(is, comments, role, c)
	}
	if !record.NoTestStands(is, comments, role) {
		return "", ""
	}
	rec, _ := record.TesterRecord(comments)
	if p.rewrites(is, c.Issue, role, rec.Body) {
		return "", ""
	}
	return "no-test-unanswered", "not moved to ready: the tester found no test possible for it as it stands, and no proof is picked; " +
		"a ready alone sends it back to its tests unchanged: pick its proof, or rewrite its " + worktext.Name(worktext.Validation) + " so a test checks it"
}

// rewrites says whether a refine of this run, done and not proposed to
// its reporter, writes another body than the one the tester read.
func (p *Plan) rewrites(is forge.Issue, issue int, role, read string) bool {
	return slices.ContainsFunc(p.Decisions, func(d Decision) bool {
		if d.Mode != record.Act || d.Act.Do != "refine" || d.Act.Issue != issue || d.Act.ToReporter {
			return false
		}
		body, _, _ := Refine(is.Body, d.Act, role)
		return record.BodyDigest(body) != read
	})
}

// RetestSpent says whether the tester's "no test possible" on an issue
// came after a retest (#1053): no second one is sent.
func RetestSpent(comments []string) bool {
	rec, ok := record.TesterRecord(comments)
	return ok && rec.Kind == record.KindNone && rec.Retried
}

// checkRetest checks a ready that sends an issue back to its tests
// unchanged (#1053): only where the tester's last word is "no test
// possible" on the body as it stands, never a second time on the tester's
// word after a retest (Proof.Retried). It records the word it answers.
func (p *Plan) checkRetest(is forge.Issue, comments []string, role string, c *record.Proposal) (rule, why string) {
	rec, ok := record.TesterRecord(comments)
	key, _ := record.RetestKey(comments)
	switch {
	case c.Proof != nil:
		return "retest-with-proof", "not moved to ready: a retest sends it to its tests, a proof kind past them: one or the other"
	case !ok || rec.Kind != record.KindNone:
		return "retest-not-asked", "not moved to ready: a retest answers the tester's \"no test possible\"; the tester said none on it — a ready alone sends it to its tests"
	case rec.Body != "" && rec.Body != record.BodyDigest(is.Body), p.rewrites(is, c.Issue, role, rec.Body):
		// Rewritten since the tester read it, or in this run: a ready
		// alone sends it to its tests, no retest spent on it.
		c.Retest = false
		return "", ""
	case RetestSpent(comments):
		return "retest-spent", "not moved to ready: it was sent back to its tests unchanged once, and the tester found no test possible again; " +
			"pick its proof, or rewrite its " + worktext.Name(worktext.Validation) + " so a test checks it"
	}
	c.Retested = key
	return "", ""
}

// PersonsPick is the proof kind a person of the project named on an issue
// after the tester's comment, `proof: <kind> — why`, the last one: the
// pick with no agent (ADR-0059, decision 4). False with none.
func PersonsPick(notes []forge.Note) (record.Proof, bool) {
	at := slices.IndexFunc(notes, func(n forge.Note) bool { return strings.Contains(n.Body, record.TesterSticky) })
	if at < 0 {
		return record.Proof{}, false
	}
	for _, n := range slices.Backward(notes[at+1:]) {
		if n.Bot || !n.Insider || n.Author == "" {
			continue
		}
		if p, ok := record.ProofNote(n.Body); ok {
			p.By = n.Author
			return p, true
		}
	}
	return record.Proof{}, false
}
