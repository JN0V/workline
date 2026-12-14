package simulator

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JN0V/workline/internal/base/clock"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
	"github.com/JN0V/workline/internal/runner"
	"github.com/JN0V/workline/internal/runner/role"
)

// normalConfig is the chain at DomoticsCore's merge policy since
// 2026-12-13, `normal`: a fix merges by policy with no person's yes once
// the reviewer's verdict is on its head (ADR-0078, decision 9).
var normalConfig = func() string {
	const cautious = "merge: {autonomy: cautious}"
	if !strings.Contains(chainConfig, cautious) {
		panic("chainConfig no longer says " + cautious + ": normalConfig would stay cautious")
	}
	return strings.Replace(chainConfig, cautious, "merge: {autonomy: normal}", 1)
}()

// hourly is the merge workflow's hourly run at at: `workline follow`
// with no verdict, the project's merge policy, on the simulated clock.
// The first one on a project marks its base read and merges nothing
// (merge-read-first): firstHourly runs it.
func (p *pair) hourly(at time.Time) *runner.Result {
	p.t.Helper()
	_ = os.Setenv(clock.Fixed, at.Format(time.RFC3339))
	pc, err := role.LoadProjectConfig(p.w.repo)
	if err != nil || pc.Merge == nil {
		p.t.Fatalf("the project's merge policy: %v", err)
	}
	var labels []string
	for _, st := range p.w.cfg.States {
		labels = append(labels, st.Label)
	}
	f := landing.Follow(landing.FollowOptions{Repo: p.w.repo, Forge: "fake:" + p.w.forge, Base: "main", RolesDir: p.w.roles,
		Merge: pc.Merge.Autonomy, Alone: pc.Merge.Alone, States: labels, Reviewer: slices.Contains(p.w.cfg.Events["merge-request"], "reviewer")})
	if f.Status != verdict.Pass {
		p.t.Fatalf("follow at %s: %s (%s) %+v", at, f.Status, f.Summary, f.Findings)
	}
	return f
}

// newNormalPair is a pair at `normal` whose roles commit as workline's
// jobs do in CI, under its App's name: the merge policy weighs a branch
// workline's own by its committer.
func newNormalPair(t *testing.T, answers map[string][]string) *pair {
	p := newPair(t, normalConfig, eventBusIssue(), answers)
	t.Setenv("GIT_COMMITTER_NAME", "workline-bot")
	return p
}

// firstHourly is the merge workflow's first run on the project, at at:
// it marks the base read, and is not weighed here.
func (p *pair) firstHourly(at time.Time) {
	p.t.Helper()
	if f := p.hourly(at); !said(f, "merge-read-first") {
		p.t.Fatalf("the first merge run: %s %+v, want the base marked read", f.Summary, f.Findings)
	}
}

// pushedAt is when the forge says the request's head was pushed.
func (p *pair) pushedAt(mr forge.FakeItem) time.Time {
	p.t.Helper()
	if len(mr.Pushes) == 0 {
		p.t.Fatalf("!%d: no push dated on the forge", mr.ID)
	}
	at, err := time.Parse(time.RFC3339, mr.Pushes[len(mr.Pushes)-1].At)
	if err != nil {
		p.t.Fatal(err)
	}
	return at
}

func said(r *runner.Result, rule string) bool {
	return slices.ContainsFunc(r.Findings, func(f verdict.Finding) bool { return f.Rule == rule })
}

// TestPairNoReviewOnTheHeadADayAsksAPerson: at `normal`, the developer's
// fix for #18, its bug reproduced by the tester's Draft, and no run of
// the pull request's line on its head, so no reviewer's verdict on it (a
// reviewer's run that fails instead gives the head a blocked-external
// verdict, which waits for a new head). The hourly merge run waits for
// the reviewer, asking nobody, 8 and 16 hours after the push on the
// simulated clock; past 24 hours it asks a person's yes, said on the pull
// request; auto-merge stays off throughout.
func TestPairNoReviewOnTheHeadADayAsksAPerson(t *testing.T) {
	p := newNormalPair(t, eventBusAnswers("developer-eventbus-fix.yaml"))
	mr := p.toDeveloperRequest()
	pushed := p.pushedAt(*mr)
	p.firstHourly(pushed)
	for _, h := range []time.Duration{8 * time.Hour, 16 * time.Hour} {
		f := p.hourly(pushed.Add(h))
		r := p.request(mr.ID)
		if !said(f, "review-to-come") || said(f, "waits-for-a-yes") || r.AutoMerge {
			t.Fatalf("%s after the push: %s %+v, auto-merge %v; want it waiting for the reviewer", h, f.Summary, f.Findings, r.AutoMerge)
		}
		if strings.Contains(strings.Join(comments(r), "\n"), "workline:merge-waits=unreviewed") {
			t.Fatalf("%s after the push, a person is asked before the reviewer's day is over", h)
		}
	}
	f := p.hourly(pushed.Add(24*time.Hour + time.Minute))
	r := p.request(mr.ID)
	if !said(f, "waits-for-a-yes") || said(f, "review-to-come") || r.AutoMerge {
		t.Fatalf("past 24 h: %s %+v, auto-merge %v; want a person's yes asked", f.Summary, f.Findings, r.AutoMerge)
	}
	if c := strings.Join(comments(r), "\n"); !strings.Contains(c, "within 24 h of its push") || !strings.Contains(c, "workline:merge-waits=unreviewed") {
		t.Errorf("the pull request does not say the reviewer's day is over:\n%s", c)
	}
	if p.count("reviewer") != 1 {
		t.Errorf("the reviewer asked %d times, want once, on the spec: the line never ran on the head", p.count("reviewer"))
	}
}

// TestPairReviewerReadsThePushMergesByPolicy: the same fix at `normal`,
// the reviewer on the pull request's line reading its head, clean,
// within the day: the hourly merge run turns auto-merge on with no
// person's yes, and the forge merges it.
func TestPairReviewerReadsThePushMergesByPolicy(t *testing.T) {
	p := newNormalPair(t, eventBusAnswers("developer-eventbus-fix.yaml"))
	p.agent.answers["reviewer"] = append(p.agent.answers["reviewer"], answerFile(t, "reviewer-change-clean.yaml"))
	mr := p.toDeveloperRequest()
	pushed := p.pushedAt(*mr)
	p.firstHourly(pushed)
	if v, ok := p.review()[mr.ID]; !ok || v.Status != verdict.Pass || reviewerOn(v) != string(verdict.Pass) {
		t.Fatalf("the head's verdict: %+v, want the reviewer's pass", v)
	}
	f := p.hourly(pushed.Add(8 * time.Hour))
	r := p.request(mr.ID)
	if !r.AutoMerge || slices.ContainsFunc(r.Labels, isAccepted) {
		t.Fatalf("a reviewed fix at normal: auto-merge %v, labels %v; want it on, no person's yes: %s %+v", r.AutoMerge, r.Labels, f.Summary, f.Findings)
	}
	p.w.forgeMerges(t, pushed.Add(8*time.Hour))
	if is := p.item(); !is.Closed {
		t.Errorf("#18 open after the merge by policy")
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
}
