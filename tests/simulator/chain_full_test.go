package simulator

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
)

// chainNightly skips a full chain's test unless SIM_CHAIN is set: the
// pairs and groups run on each pull request, the full chain nightly, in
// the simulator's seeds job (ADR-0078, step 2).
func chainNightly(t *testing.T) {
	t.Helper()
	if os.Getenv("SIM_CHAIN") == "" {
		t.Skip("the full chain: run nightly with SIM_CHAIN=1")
	}
}

// TestChainIssueToMerge: DomoticsCore's line whole, from the issue a
// person put on it to the merge, every hand-off on answers some of which
// are slightly off, as real ones were:
//
//   - the product owner readies the issue, its answer fenced in ```yaml;
//   - the spec reviewer finds nothing, its empty list fenced;
//   - the tester's first Wrap test is weak; its second reader objects;
//     its second answer is the Draft;
//   - the developer's first fix hands out 0 after the wrap;
//   - its pull request's line: the committer, the documentalist, the
//     static gate, the tester and the reviewer, which blocks;
//   - the developer's review round, a new head, which makes the event
//     bus page suspect: the documentalist vouches for it, the gate and
//     the reviewer pass it;
//   - the person's yes arms auto-merge, the forge merges, the issue
//     closes, the tester's Draft closes, the line asks nobody after.
func TestChainIssueToMerge(t *testing.T) {
	chainNightly(t)
	p := newPair(t, chainConfig, eventBusIssue(), map[string][]string{
		"product-owner": {"product-owner-eventbus-fenced.yaml"},
		"reviewer":      {"reviewer-spec-clean-fenced.yaml", "reviewer-blocks-zero.yaml", "reviewer-change-clean.yaml"},
		"tester":        {"tester-eventbus-wrap-weak.yaml", "tester-eventbus-wrap.yaml"},
		secondReader:    {"second-reader-objects-skip-zero.yaml"},
		"judge":         {"judge-red-on-then.yaml", "judge-red-on-then.yaml"},
		"developer":     {"developer-eventbus-fix-zero.yaml", "developer-eventbus-fix-next.yaml"},
		"documentalist": {"documentalist-eventbus-vouches.yaml"},
	})
	p.withDoc()

	// The issue's line, to the developer's pull request.
	p.until(2, "needs-tests", needsTests)
	p.until(4, "ready", isReady)
	if d := p.testerDraft(); d == nil || !strings.Contains(p.git("show", "origin/"+d.Branch+":"+testFile), "first == 1") {
		t.Fatalf("the tester's Draft does not hold the tightened Wrap test: %+v", d)
	}
	p.until(3, "the developer's pull request", func(forge.FakeItem) bool { return p.developerRequest() != nil })
	mr := p.developerRequest()

	// The pull request's line on its first head: the reviewer blocks.
	first, ok := p.review()[mr.ID]
	if !ok {
		t.Fatalf("!%d's first head not judged", mr.ID)
	}
	lineRan(t, first, verdict.Block)
	if reviewerOn(first) != string(verdict.Block) {
		t.Fatalf("the first head's reviewer: %q, want its block", reviewerOn(first))
	}

	// The developer's round, then the line on its new head.
	var second landing.HeadVerdict
	for range 3 {
		p.tick()
		if r := p.request(mr.ID); r.Merged {
			t.Fatalf("merged while the reviewer's block holds: %+v", r)
		}
		p.rounds()
		if v, ok := p.review()[mr.ID]; ok {
			second = v
			break
		}
	}
	if second.Head == "" || second.Head == first.Head {
		t.Fatalf("no new head reviewed in 3 ticks; roles asked %v, last tick: %s", p.agent.roles(), p.last.Summary)
	}
	lineRan(t, second, verdict.Pass)
	if task := p.taskOf("documentalist", 1); !strings.Contains(task, eventBusDocPath) {
		t.Errorf("the documentalist's task names no event bus page:\n%s", task)
	}
	vouched(t, strings.Join(comments(p.request(mr.ID)), "\n"), second.Head)

	// The person's yes, the forge's merge, the line after it.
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
	n := len(p.agent.calls)
	p.tick()
	if len(p.agent.calls) != n {
		t.Errorf("the line asked %v after the merge", p.agent.roles()[n:])
	}
	is := p.item()
	if l := slices.DeleteFunc(slices.Clone(is.Labels), func(l string) bool { return !strings.HasPrefix(l, "workline:") }); len(l) > 0 {
		t.Errorf("the line's labels left on the closed issue: %v", l)
	}
	if d := p.testerDraft(); d == nil || !d.Closed || d.Merged {
		t.Errorf("the tester's Draft not closed unmerged: %+v", d)
	}
	want := []string{"product-owner", "reviewer", "tester", "tester", "developer", "reviewer", "developer", "documentalist", "reviewer"}
	if got := p.chain(); !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v", got, want)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
}

// lineRan checks the pull request's line ran whole on a head, in
// DomoticsCore's order, the gate among its steps, each before the
// reviewer passing, and the head's verdict is want.
func lineRan(t *testing.T, v landing.HeadVerdict, want string) {
	t.Helper()
	var names []string
	for _, s := range v.Steps {
		names = append(names, s.Name)
	}
	if line := []string{"committer", "documentalist", "gate:static", "tester", "reviewer"}; !slices.Equal(names, line) {
		t.Errorf("the line on %.7s ran %v, want %v", v.Head, names, line)
	}
	for _, s := range v.Steps {
		if s.Name != "reviewer" && s.Status != verdict.Pass {
			t.Errorf("the %s's step on %.7s: %s %+v, want pass", s.Name, v.Head, s.Status, s.Findings)
		}
	}
	if v.Status != want {
		t.Errorf("the verdict on %.7s: %s %+v, want %s", v.Head, v.Status, v.Findings, want)
	}
}
