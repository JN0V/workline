package simulator

// A group test runs three roles or more over one issue or one pull
// request, through the real engine, with scripted answers: what a pair
// cannot show, a hand-off read by the role after the next one.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/landing"
)

// eventBusDoc is a page of DomoticsCore's docs on the event bus, in the
// shape of its docs/components/core/ pages (DomoticsCore #293): its
// sources the header, checked at the commit given. Rebuilt for the
// fixture: what it says holds before and after the Wrap fix.
const eventBusDoc = `---
type: reference
sources: [DomoticsCore-Core/include/DomoticsCore/EventBus.h]
checked: %s
---
# Event bus

## Subscriptions

- ` + "`subscribe(topic, handler)`" + ` returns the subscription's number, taken from the counter ` + "`nextId`" + `, which starts at 1.
- ` + "`unsubscribe(number)`" + ` removes that subscription alone.
- ` + "`publish(topic, payload)`" + ` calls each handler of the topic at once.
`

const eventBusDocPath = "docs/components/core/eventbus.md"

// withDoc puts the event bus page on main, checked at main's head.
func (p *pair) withDoc() {
	p.t.Helper()
	head := p.git("rev-parse", "--short=12", "main")
	file := filepath.Join(p.w.repo, eventBusDocPath)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(eventBusDoc, "%s", head, 1)), 0o644); err != nil {
		p.t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "--no-verify", "-m", "docs(core): the event bus page"}, {"push", "-q", "--no-verify", "origin", "main"}} {
		if err := gitIn(p.w.repo, args...); err != nil {
			p.t.Fatal(err)
		}
	}
}

// contribution is a person's pull request on the forge: a branch from
// main with files written whole, one commit per subject, opened out of
// Draft with body, its id given back.
func (p *pair) contribution(id int, branch, title, body string, commits ...commitOf) forge.FakeItem {
	p.t.Helper()
	if err := gitIn(p.w.repo, "checkout", "-q", "-b", branch, "main"); err != nil {
		p.t.Fatal(err)
	}
	for _, c := range commits {
		for path, content := range c.files {
			file := filepath.Join(p.w.repo, path)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				p.t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
				p.t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"add", "."}, {"commit", "-q", "--no-verify", "-m", c.subject}} {
			if err := gitIn(p.w.repo, args...); err != nil {
				p.t.Fatal(err)
			}
		}
	}
	for _, args := range [][]string{{"push", "-q", "--no-verify", "origin", branch}, {"checkout", "-q", "main"}} {
		if err := gitIn(p.w.repo, args...); err != nil {
			p.t.Fatal(err)
		}
	}
	mr := forge.FakeItem{ID: id, Branch: branch, Base: "main", Title: title, Body: body, Author: "JN0V", Insider: true,
		Labels: []string{}, Comments: []forge.FakeComment{}}
	s := p.w.state(p.t)
	s.MergeRequests = append(s.MergeRequests, mr)
	p.w.save(p.t, s)
	return mr
}

// commitOf is one commit of a contribution: its subject, its files.
type commitOf struct {
	subject string
	files   map[string]string
}

// stepOf is the step name's status in v, "" when it did not run.
func stepOf(v landing.HeadVerdict, name string) landing.StepStatus {
	for _, s := range v.Steps {
		if s.Name == name {
			return s
		}
	}
	return landing.StepStatus{}
}

// personFix is a person's Wrap fix to the fixture's EventBus.h, its own
// way: subscribe takes its number from next(), which skips 0 and any
// number still held. The line that read nextId changes, which the event
// bus page names (eventBusDoc): the page is suspect.
const personFix = `// The event bus: subscribe and unsubscribe by id.
#pragma once
#include <cstdint>
#include <functional>
#include <map>
#include <string>

namespace DomoticsCore {

class EventBus {
public:
    using Handler = std::function<void(const std::string&)>;

    uint32_t subscribe(const std::string& topic, Handler h) {
        uint32_t id = next();
        subs_[id] = {topic, std::move(h)};
        return id;
    }

    void unsubscribe(uint32_t id) { subs_.erase(id); }

    void publish(const std::string& topic, const std::string& payload) {
        for (auto& s : subs_)
            if (s.second.first == topic) s.second.second(payload);
    }

private:
    // next gives a number no live subscription holds, never 0, even
    // after the counter wraps.
    uint32_t next() {
        uint32_t id = nextId++;
        while (id == 0 || subs_.count(id) != 0) id = nextId++;
        return id;
    }

    uint32_t nextId = 1;
    std::map<uint32_t, std::pair<std::string, Handler>> subs_;
};

}  // namespace DomoticsCore
`

// personRequest is the person's pull request of the Wrap fix, its one
// commit's subject given, on the event bus page.
func personRequest(t *testing.T, answers map[string][]string, subject string) (*pair, forge.FakeItem) {
	p := newPair(t, chainConfig, eventBusIssue(), answers)
	p.withDoc()
	mr := p.contribution(30, "fix/eventbus-wrap", "fix(core): subscription numbers never repeat after the wrap", "Closes #18\n",
		commitOf{subject, map[string]string{"DomoticsCore-Core/include/DomoticsCore/EventBus.h": personFix}})
	return p, mr
}

// TestGroupRequestCodeStopsTheLine: the person's commit subject carries
// the issue's code, as DomoticsCore's issue titles did ("LO-4: EventBus
// nextId overflow after 4B cycles", DomoticsCore #160). On the pull
// request's line (committer, documentalist, gate, tester, reviewer), the
// committer blocks on the code with no agent, and the line stops there,
// failing closed (docs/spec/routing.md): neither the documentalist's nor
// the reviewer's agent is asked on a head that cannot merge.
func TestGroupRequestCodeStopsTheLine(t *testing.T) {
	p, mr := personRequest(t, nil, "fix(core): LO-4 EventBus nextId overflow after 4B cycles")
	v, ok := p.review()[mr.ID]
	if !ok {
		t.Fatalf("!%d not judged", mr.ID)
	}
	if c := stepOf(v, "committer"); c.Status != verdict.Block || !slices.ContainsFunc(c.Findings, func(f verdict.Finding) bool {
		return f.Rule == "internal-code" && strings.Contains(f.Message, "LO-4")
	}) {
		t.Errorf("the committer's step: %+v, want a block on LO-4", c)
	}
	if v.Status != verdict.Block {
		t.Errorf("the head's verdict: %s, want the committer's block", v.Status)
	}
	for _, name := range []string{"documentalist", "reviewer"} {
		if s := stepOf(v, name); s.Name != "" {
			t.Errorf("the %s ran past the committer's block: %+v", name, s)
		}
	}
	if len(p.agent.calls) > 0 {
		t.Errorf("agents asked past the block: %v", p.agent.roles())
	}
}

// TestGroupRequestCommitterDocumentalistReviewer: the person's pull
// request, its subject clean, makes the event bus page suspect. The
// committer passes with no agent; the documentalist's agent reads the
// page, still true, and vouches for it, as DomoticsCore's gardening did
// for a page still true (DomoticsCore #293): its fix goes in a comment,
// nothing pushed, and it never blocks; the reviewer reads the change,
// clean. The head passes, the gate's step among those run.
func TestGroupRequestCommitterDocumentalistReviewer(t *testing.T) {
	p, mr := personRequest(t, map[string][]string{
		"documentalist": {"documentalist-eventbus-vouches.yaml"},
		"reviewer":      {"reviewer-change-clean.yaml"},
	}, "fix(core): skip live numbers when the event bus counter wraps")
	head := p.git("rev-parse", "origin/"+mr.Branch)
	v, ok := p.review()[mr.ID]
	if !ok {
		t.Fatalf("!%d not judged", mr.ID)
	}
	for _, name := range []string{"committer", "documentalist", "gate:static", "tester", "reviewer"} {
		if s := stepOf(v, name); s.Status != verdict.Pass {
			t.Errorf("the %s's step: %+v, want pass", name, s)
		}
	}
	if v.Status != verdict.Pass {
		t.Errorf("the head's verdict: %s %+v, want pass", v.Status, v.Findings)
	}
	if got := p.chain(); !slices.Equal(got, []string{"documentalist", "reviewer"}) {
		t.Errorf("agents asked %v, want the documentalist then the reviewer (the committer asks none on commits made)", got)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if task := p.taskOf("documentalist", 1); !strings.Contains(task, eventBusDocPath) {
		t.Errorf("the documentalist's task names no event bus page:\n%s", task)
	}
	if got := p.git("rev-parse", "origin/"+mr.Branch); got != head {
		t.Errorf("the branch moved: %s, was %s; the documentalist pushes nothing to a person's pull request", got, head)
	}
	vouched(t, strings.Join(comments(p.request(mr.ID)), "\n"), head)
}

// vouchedAt finds the `checked` a vouch's diff proposes.
var vouchedAt = regexp.MustCompile(`(?m)^\+checked: ([0-9a-f]{7,40})\s*$`)

// vouched checks the documentalist's vouch is proposed on the pull
// request: a comment names the event bus page and holds its diff,
// `checked` moved to head, every placeholder filled (fromTask).
func vouched(t *testing.T, comments, head string) {
	t.Helper()
	m := vouchedAt.FindStringSubmatch(comments)
	if !strings.Contains(comments, eventBusDocPath) || m == nil || !strings.HasPrefix(head, m[1]) || strings.Contains(comments, "{{") {
		t.Errorf("no comment on the pull request proposes the page's `checked` moved to %.12s:\n%s", head, comments)
	}
}

// TestGroupRequestOffAnswersInform: the same pull request, two answers
// slightly off. The documentalist's fix grows the page past a tenth with a
// sentence the change did not call for, which its judge finds in no
// source; the reviewer warns, an Important it does not block on, as
// DomoticsCore #262's first round did. On a pull request neither holds the
// merge: the judge's no is a warning, nothing of the patch applied, the
// documentalist not asked again, the page left to the weekly docs run; the
// reviewer's warning reaches the pull request. The head passes.
func TestGroupRequestOffAnswersInform(t *testing.T) {
	p, mr := personRequest(t, map[string][]string{
		"documentalist": {"documentalist-eventbus-grows.yaml"},
		"judge":         {"judge-eventbus-grows-no.yaml"},
		"reviewer":      {"reviewer-warns-unbounded-loop.yaml"},
	}, "fix(core): skip live numbers when the event bus counter wraps")
	v, ok := p.review()[mr.ID]
	if !ok {
		t.Fatalf("!%d not judged", mr.ID)
	}
	if v.Status != verdict.Pass {
		t.Errorf("the head's verdict: %s %+v, want pass: neither a warning nor a grown page holds it", v.Status, v.Findings)
	}
	if !slices.ContainsFunc(v.Findings, func(f verdict.Finding) bool { return f.Rule == "judged-no" && f.Level == "warn" }) {
		t.Errorf("the head's findings: %+v, want the grown patch refused by its judge, as a warning (judged-no)", v.Findings)
	}
	if got := p.chain(); !slices.Equal(got, []string{"documentalist", "reviewer"}) {
		t.Errorf("agents asked %v, want the documentalist once then the reviewer", got)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	c := strings.Join(comments(p.request(mr.ID)), "\n")
	if !strings.Contains(c, "loops forever") {
		t.Errorf("the reviewer's warning is not on the pull request:\n%s", c)
	}
	// Refused, the page is left to the weekly docs run (ADR-0051): the
	// sentence is never proposed to the person.
	if strings.Contains(c, "long-running devices safe") {
		t.Errorf("the grown sentence is proposed on the pull request:\n%s", c)
	}
}

// TestGroupRequestReaderNoAnswerIsSaid: the issue's line to the
// developer's pull request (product owner, spec reviewer, tester,
// developer), then the pull request's line, whose reader gives no answer
// before the role's timeout: the change is not reviewed, the head held
// (blocked-external), as the reviewer's docs say (#2805). Then three
// reconciles, no push: the developer has no finding to fix, and the
// reconciler only says the pull request stalled, in its job's summary.
// No comment on the pull request says the change was not reviewed, nor
// its next step (the reader asked again, or a person). Whether the
// reader is asked again on the same head is not checked here: the
// pair's review judges a head once (pair.review).
func TestGroupRequestReaderNoAnswerIsSaid(t *testing.T) {
	t.Skip("red: #2927")
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers("developer-eventbus-fix.yaml"))
	p.agent.answers["reviewer"] = append(p.agent.answers["reviewer"], answerFile(t, "reviewer-reader-times-out.yaml"))
	mr := p.toDeveloperRequest()
	first, ok := p.review()[mr.ID]
	if !ok || reviewerOn(first) != verdict.BlockedExternal {
		t.Fatalf("the first head's reviewer: %q, want no answer held (blocked-external)", reviewerOn(first))
	}
	for range 3 {
		p.tick()
		p.rounds()
	}
	c := comments(p.request(mr.ID))
	if !slices.ContainsFunc(c, saysNextStep) {
		t.Errorf("no comment on the pull request says the change was not reviewed and its next step; last tick: %s\n%s", p.last.Summary, strings.Join(c, "\n"))
	}
}

// saysNextStep: a comment says the change was not reviewed and what
// comes next, the reader asked again or a person.
func saysNextStep(c string) bool {
	return strings.Contains(c, "not reviewed") && (strings.Contains(c, "next") || strings.Contains(c, "again") || strings.Contains(c, "a person"))
}

// TestGroupRequestNoFixRoundOnABlockMoves: the developer's first fix
// hands out 0 after the wrap; the reviewer blocks; the round fixes it;
// the reviewer repeats its block on the fixed head, as an answered
// finding was held again (#1356). The developer's next round holds the
// finding wrong, a note and no patch, as its task asks: "The reviewer
// decides a finding is fixed." A round with no fix waits for the tester
// or blocks its issue for a person (roles/developer/docs/review-held.md),
// as a red check it does not fix does; here neither: no push comes, the
// issue stays the developer's, and only the reconciler's summary says
// the pull request stalled. The test wants the issue blocked for a
// person, a comment posted or edited after the round naming the finding
// and quoting the round's note; the reviewer asked again on the same head
// is not checked here: the pair's review judges a head once
// (pair.review).
func TestGroupRequestNoFixRoundOnABlockMoves(t *testing.T) {
	t.Skip("red: #2926")
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers("developer-eventbus-fix-zero.yaml", "developer-eventbus-fix.yaml", "developer-eventbus-holds-wrong.yaml"))
	p.agent.answers["reviewer"] = append(p.agent.answers["reviewer"], answerFile(t, "reviewer-blocks-zero.yaml"), answerFile(t, "reviewer-blocks-zero-stale.yaml"))
	mr := p.toDeveloperRequest()
	p.review()
	// before are the issue's comments as they stood before the round with
	// no fix: one it posts or edits after is not among them.
	var before []string
	for range 6 {
		p.tick()
		if p.count("developer") < 3 {
			before = comments(p.item())
		}
		p.rounds()
		p.review()
		if hasLabel(p.item(), "workline:blocked") {
			break
		}
	}
	if c := p.count("developer"); c != 3 {
		t.Fatalf("the developer asked %d times, want 3: its pull request, its fix, its round with no fix; roles %v", c, p.chain())
	}
	is := p.item()
	named := slices.ContainsFunc(comments(is), func(c string) bool {
		return !slices.Contains(before, c) && strings.Contains(c, "hands out 0") && strings.Contains(c, "id == 0")
	})
	if !hasLabel(is, "workline:blocked") || !named {
		t.Errorf("after a round with no fix on the reviewer's block, the issue is not blocked for a person, one comment after the round naming the finding and the round's note: labels %v, named %v; last tick: %s\n%s",
			is.Labels, named, p.last.Summary, strings.Join(comments(is), "\n"))
	}
	if r := p.request(mr.ID); r.Merged {
		t.Errorf("merged with the reviewer's block unanswered: %+v", r)
	}
}
