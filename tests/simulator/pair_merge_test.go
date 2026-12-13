package simulator

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/line/landing"
)

// TestPairReviewPassPersonMergeDone: the reviewer passes the developer's
// pull request; the project's policy (cautious) waits for a person, so
// nothing arms before their label; with `workline:accepted` on it, the
// kept verdict arms auto-merge; the forge merges, which closes the
// issue; CI's run on that push to main closes the tester's Draft and
// takes the line's labels off the issue; the line's next run asks
// nobody.
func TestPairReviewPassPersonMergeDone(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers("developer-eventbus-fix.yaml"))
	p.agent.answers["reviewer"] = append(p.agent.answers["reviewer"], answerFile(t, "reviewer-change-clean.yaml"))
	mr := p.toDeveloperRequest()
	v, ok := p.review()[mr.ID]
	if !ok || v.Status != verdict.Pass || reviewerOn(v) != string(verdict.Pass) {
		t.Fatalf("the head's verdict: %+v, want the reviewer's pass", v)
	}
	// The documentalist is on the line; it informs, never blocks.
	if i := slices.IndexFunc(v.Steps, func(st landing.StepStatus) bool { return st.Name == "documentalist" }); i < 0 {
		t.Errorf("no documentalist's step on the line: %+v", v.Steps)
	} else if v.Steps[i].Status != verdict.Pass {
		t.Errorf("the documentalist's step holds the merge: %+v", v.Steps[i])
	}
	p.keep(mr.ID, true)
	if r := p.request(mr.ID); r.AutoMerge {
		t.Fatalf("auto-merge on with no person's yes, at cautious")
	}
	s := p.w.state(t)
	for i := range s.MergeRequests {
		if s.MergeRequests[i].ID == mr.ID {
			yes(&s.MergeRequests[i], p.at)
		}
	}
	p.w.save(t, s)
	p.keep(mr.ID, true)
	if r := p.request(mr.ID); !r.AutoMerge {
		t.Fatalf("auto-merge off after the person's yes on a passed head: %+v", r)
	}
	did := p.w.forgeMerges(t, p.at)
	if is := p.item(); !is.Closed {
		t.Fatalf("#18 open after the merge: %v", did)
	}
	p.pushed()
	p.tick()
	is := p.item()
	if l := slices.DeleteFunc(slices.Clone(is.Labels), func(l string) bool { return !strings.HasPrefix(l, "workline:") }); len(l) > 0 {
		t.Errorf("the line's labels left on the closed issue: %v", l)
	}
	if d := p.testerDraft(); d == nil || !d.Closed || d.Merged {
		t.Errorf("the tester's Draft not closed unmerged: %+v", d)
	}
	if got := p.chain(); !slices.Equal(got, []string{"product-owner", "reviewer", "tester", "developer", "reviewer"}) {
		t.Errorf("roles asked %v", got)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
}
