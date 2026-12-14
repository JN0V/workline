package simulator

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/line/states"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/agent"
)

// review is CI's run on a push to a pull request: for each open one out
// of Draft whose head the line has not judged yet, the line of the event
// `merge-request` on that head, its verdict kept (`workline route
// --verdict`). It returns the heads judged, by request.
func (p *pair) review() map[int]landing.HeadVerdict {
	p.t.Helper()
	_ = gitIn(p.w.repo, "fetch", "-q", "origin")
	defer agent.Hook("pair", p.agent)()
	out := map[int]landing.HeadVerdict{}
	for _, mr := range p.w.state(p.t).MergeRequests {
		if mr.Closed || mr.Draft || mr.Branch == "" {
			continue
		}
		head := p.w.rev(p.t, "origin/"+mr.Branch)
		if v, ok := p.verdicts[mr.ID]; ok && v.Head == head {
			continue
		}
		base := p.w.rev(p.t, "origin/main")
		// CI runs it on a checkout of the head.
		if err := gitIn(p.w.repo, "checkout", "-q", "--detach", head); err != nil {
			p.t.Fatal(err)
		}
		res := states.RunWith("merge-request", runner.Options{Repo: p.w.repo, RolesDir: p.w.roles, AI: "hook:pair", Forge: "fake:" + p.w.forge,
			Target: &forge.Target{Kind: "merge-request", ID: mr.ID}, Branch: mr.Branch,
			Inputs: map[string]string{"range": base + ".." + head}}, &states.Gates{})
		if err := gitIn(p.w.repo, "checkout", "-q", "main"); err != nil {
			p.t.Fatal(err)
		}
		v := res.HeadVerdict(head)
		if p.verdicts == nil {
			p.verdicts = map[int]landing.HeadVerdict{}
		}
		p.verdicts[mr.ID] = v
		out[mr.ID] = v
		p.keep(mr.ID, false)
	}
	return out
}

// rounds are CI's jobs the last tick listed: for each review round due,
// `workline develop --merge-request <n>` on a checkout of its branch,
// said by its `review-round-due` finding, at the pair's clock. It returns the requests a round ran on.
func (p *pair) rounds() []int {
	p.t.Helper()
	defer agent.Hook("pair", p.agent)()
	var ran []int
	for _, x := range p.last.Findings {
		var id int
		if _, err := fmt.Sscanf(x.Where, "merge request %d", &id); x.Rule != "review-round-due" || err != nil {
			continue
		}
		r := p.request(id)
		for _, args := range [][]string{{"fetch", "-q", "origin", r.Branch}, {"checkout", "-q", "-B", r.Branch, "FETCH_HEAD"}} {
			if err := gitIn(p.w.repo, args...); err != nil {
				p.t.Fatal(err)
			}
		}
		res := runner.Run(runner.Options{Repo: p.w.repo, RolesDir: p.w.roles, Role: "developer", Event: "review", AI: "hook:pair",
			Forge: "fake:" + p.w.forge, Target: &forge.Target{Kind: "merge-request", ID: r.ID}, Command: "workline develop"})
		if err := gitIn(p.w.repo, "checkout", "-q", "main"); err != nil {
			p.t.Fatal(err)
		}
		if at, ok := clock.FixedAt(); ok { // the round's clock, the last tick's
			p.w.datePushes(at)
		}
		p.t.Logf("tick %d: the round on !%d: %s %s", p.ticks, r.ID, res.Status, res.Summary)
		ran = append(ran, r.ID)
	}
	return ran
}

// pushed is `workline follow` on a push to the default branch, with no
// verdict: what a merge left open tended.
func (p *pair) pushed() {
	p.t.Helper()
	var labels []string
	for _, st := range p.w.cfg.States {
		labels = append(labels, st.Label)
	}
	f := landing.Follow(landing.FollowOptions{Repo: p.w.repo, Forge: "fake:" + p.w.forge, Base: "main", RolesDir: p.w.roles,
		Merge: "cautious", States: labels})
	if f.Status != verdict.Pass {
		p.t.Fatalf("follow on main: %s (%s) %+v", f.Status, f.Summary, f.Findings)
	}
}

// keep is `workline follow --verdict` on the request: the line's
// verdict on its head kept on the forge, alone (CI's job of its own,
// only), or then weighed with the project's merge policy and the
// person's yes, auto-merge on when they allow it.
func (p *pair) keep(id int, weigh bool) {
	p.t.Helper()
	v, ok := p.verdicts[id]
	if !ok {
		p.t.Fatalf("!%d: no verdict kept", id)
	}
	file := filepath.Join(p.t.TempDir(), fmt.Sprintf("verdict-%d.json", id))
	if err := landing.WriteVerdict(file, v); err != nil {
		p.t.Fatal(err)
	}
	var labels []string
	for _, st := range p.w.cfg.States {
		labels = append(labels, st.Label)
	}
	f := landing.Follow(landing.FollowOptions{Repo: p.w.repo, Forge: "fake:" + p.w.forge, Base: "main", RolesDir: p.w.roles,
		Merge: "cautious", Verdict: file, VerdictOnly: !weigh, States: labels, Reviewer: slices.Contains(p.w.cfg.Events["merge-request"], "reviewer")})
	if f.Status != verdict.Pass {
		p.t.Fatalf("follow on !%d: %s (%s) %+v", id, f.Status, f.Summary, f.Findings)
	}
}

// request is the pull request id as the forge holds it now.
func (p *pair) request(id int) forge.FakeItem {
	p.t.Helper()
	for _, mr := range p.w.state(p.t).MergeRequests {
		if mr.ID == id {
			return mr
		}
	}
	p.t.Fatalf("no !%d on the forge", id)
	return forge.FakeItem{}
}

// TestPairDeveloperReviewerDeveloper: the developer's pull request, green
// on the Wrap test, still hands out 0 after the wrap; the reviewer blocks
// on it, and the person's yes on that head arms nothing; a review round
// is due, the developer's task holds the block, its fix is a new head,
// the tester's test unchanged; the reviewer reads that head, clean. The
// reader's answer form (inventory R1) is not asserted, only its verdict.
func TestPairDeveloperReviewerDeveloper(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers("developer-eventbus-fix-zero.yaml", "developer-eventbus-fix.yaml"))
	p.agent.answers["reviewer"] = append(p.agent.answers["reviewer"], answerFile(t, "reviewer-blocks-zero.yaml"), answerFile(t, "reviewer-change-clean.yaml"))
	mr := p.toDeveloperRequest()
	first, ok := p.review()[mr.ID]
	if !ok || first.Status != verdict.Block || reviewerOn(first) != string(verdict.Block) {
		t.Fatalf("the first head's verdict: %+v, want the reviewer's block", first)
	}
	if !slices.ContainsFunc(first.Findings, func(f verdict.Finding) bool {
		return f.Where == "DomoticsCore-Core/include/DomoticsCore/EventBus.h:17" && strings.Contains(f.Message, "hands out 0")
	}) {
		t.Errorf("the block is not at its place: %+v", first.Findings)
	}
	// The person's yes on the blocked head, weighed: at cautious it is
	// all a passed head needs (TestPairReviewPassPersonMergeDone), so
	// auto-merge staying off is the block holding.
	s := p.w.state(t)
	for i := range s.MergeRequests {
		if s.MergeRequests[i].ID == mr.ID {
			yes(&s.MergeRequests[i], p.at)
		}
	}
	p.w.save(t, s)
	p.keep(mr.ID, true)
	if r := p.request(mr.ID); r.AutoMerge || r.Merged {
		t.Fatalf("auto-merge on with the person's yes on a blocked head: %+v", r)
	}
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
	if second.Head == "" {
		t.Fatalf("no new head reviewed in 3 ticks; roles asked %v, last tick: %s", p.agent.roles(), p.last.Summary)
	}
	if got, want := p.chain(), []string{"product-owner", "reviewer", "tester", "developer", "reviewer", "developer", "reviewer"}; !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v: one round", got, want)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if task := p.taskOf("developer", 2); !strings.Contains(task, "subscribe hands out 0") {
		t.Errorf("the developer's round task holds no block:\n%s", task)
	}
	if second.Head == first.Head || second.Status != verdict.Pass || reviewerOn(second) != string(verdict.Pass) {
		t.Errorf("the round's head: %+v, want a new head, the reviewer clean", second)
	}
	if !strings.Contains(p.git("show", second.Head+":DomoticsCore-Core/include/DomoticsCore/EventBus.h"), "id == 0") {
		t.Errorf("the round's fix is not on the new head")
	}
	if a, b := p.git("rev-parse", "origin/workline/tester/issue-18:"+testFile), p.git("rev-parse", second.Head+":"+testFile); a != b {
		t.Errorf("the tester's test changed in the round: %s, was %s", b, a)
	}
	if is := p.item(); is.Closed {
		t.Errorf("#18 closed with no merge")
	}
}
