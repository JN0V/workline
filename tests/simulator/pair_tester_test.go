package simulator

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
)

// eventBusIssue is the trial copy's #18 (DomoticsCore #160) as the trial
// held it when its product owner readied it (traces/trial-18.json): Need
// and Validation a person's, Verification and Scope already written.
func eventBusIssue() forge.FakeItem {
	return forge.FakeItem{ID: 18, Title: "EventBus nextId overflow after 4B cycles", Author: "JN0V", Insider: true,
		Body: "The event bus gives each subscription a 32-bit number from a counter. After about 4 billion subscribe calls the counter wraps and numbers repeat. " +
			"A repeated number could make `unsubscribe` remove the wrong handler.\n\n" +
			"## Need\n\nAs an owner of a device that runs for years, I want subscription numbers never to repeat, so that removing one handler cannot remove another.\n\n" +
			"## Validation\n\n" +
			"- **Wrap:** Given an event bus whose counter is near its limit, When a handler subscribes and then unsubscribes, Then only that handler is removed.\n" +
			"- **Normal use:** Given a fresh bus, When handlers subscribe, Then each gets its own number.\n\n" +
			"---\n\n## Verification\n\n" +
			"- A test sets the counter near the limit in the Core event bus tests (`test_eventbus`). It proves that numbers stay unique across the wrap, or that the wrap is refused.\n\n" +
			"## Scope\n\nThe `nextId` counter and the subscribe and unsubscribe functions in `DomoticsCore-Core/include/DomoticsCore/EventBus.h`.\n"}
}

// testerDraft is the tester's Draft pull request for the issue, nil when none.
func (p *pair) testerDraft() *forge.FakeItem {
	s := p.w.state(p.t)
	for i, mr := range s.MergeRequests {
		if mr.Branch == "workline/tester/issue-18" {
			return &s.MergeRequests[i]
		}
	}
	return nil
}

// testFile is the Wrap test the tester writes (tester-eventbus-wrap.yaml).
const testFile = "DomoticsCore-Core/test/test_eventbus_id_wrap/test_eventbus_id_wrap.cpp"

// git runs git in the pair's repository, origin fetched, and gives its
// output; the test fails on an error.
func (p *pair) git(args ...string) string {
	p.t.Helper()
	if err := gitIn(p.w.repo, "fetch", "-q", "origin"); err != nil {
		p.t.Fatal(err)
	}
	cmd := exec.Command("git", append([]string{"-C", p.w.repo}, args...)...)
	cmd.Env = simEnv()
	out, err := cmd.Output()
	if err != nil {
		p.t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// isReady: the issue handed to the developer.
func isReady(is forge.FakeItem) bool { return hasLabel(is, "workline:ready") }

// TestPairProductOwnerToTester: the product owner readies an issue whose
// Validation names two scenarios; the spec reviewer finds nothing; the
// issue goes to the tester, whose task holds both scenarios. Its Wrap
// test, red on the base, is on its Draft, which refers to the issue
// without closing it; the issue is ready for the developer. What the
// tester says of Normal use (no new test) is not asserted: its form is
// step 3's (inventory T3, T10).
func TestPairProductOwnerToTester(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers())
	p.until(2, "needs-tests", needsTests)
	is := p.until(3, "ready", isReady)
	if got := p.chain(); !slices.Equal(got, []string{"product-owner", "reviewer", "tester"}) {
		t.Errorf("roles asked %v, want the product owner, the reviewer, the tester", got)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	task := p.taskOf("tester", 1)
	for _, s := range []string{"**Wrap:**", "**Normal use:**"} {
		if !strings.Contains(task, s) {
			t.Errorf("the tester's task holds no scenario %s:\n%s", s, task)
		}
	}
	d := p.testerDraft()
	if d == nil || !d.Draft || d.Closed {
		t.Fatalf("no open Draft on the tester's branch: %+v", d)
	}
	if !strings.Contains(d.Body, "#18") || closes.MatchString(d.Body) {
		t.Errorf("the Draft must refer to #18, never close it:\n%s", d.Body)
	}
	if !strings.Contains(p.git("show", "origin/workline/tester/issue-18:"+testFile), "void test_wrap(void)") {
		t.Errorf("the Wrap test is not on the tester's branch")
	}
	if !strings.Contains(strings.Join(comments(*d), "\n"), "test_eventbus_id_wrap.test_wrap") {
		t.Errorf("the Draft's record names no Wrap test red on the base:\n%s", strings.Join(comments(*d), "\n"))
	}
	if !strings.Contains(strings.Join(comments(is), "\n"), "workline:sticky=tester/issue") {
		t.Errorf("the tester said nothing on the issue")
	}
}

// eventBusAnswers are the issue's answers up to the tester's Draft, and
// the developer's after.
func eventBusAnswers(developer ...string) map[string][]string {
	return map[string][]string{
		"product-owner": {"product-owner-eventbus.yaml"},
		"reviewer":      {"reviewer-spec-clean-eventbus.yaml"},
		"tester":        {"tester-eventbus-wrap.yaml"},
		secondReader:    {"second-reader-no-objection.yaml"},
		"judge":         {"judge-red-on-then.yaml"},
		"developer":     developer,
	}
}

// developerRequest is the developer's pull request for the issue, nil when none.
func (p *pair) developerRequest() *forge.FakeItem {
	s := p.w.state(p.t)
	for i, mr := range s.MergeRequests {
		if strings.HasPrefix(mr.Branch, "workline/developer/") {
			return &s.MergeRequests[i]
		}
	}
	return nil
}

// toDeveloperRequest ticks the issue to the developer's pull request.
func (p *pair) toDeveloperRequest() *forge.FakeItem {
	p.t.Helper()
	p.until(4, "ready", isReady)
	p.until(3, "the developer's pull request", func(forge.FakeItem) bool { return p.developerRequest() != nil })
	return p.developerRequest()
}

// TestPairTesterToDeveloper: the tester's Draft holds the Wrap test, red
// on the base; the developer claims the issue and builds on the tester's
// branch; its fix makes the test green. Its pull request closes the
// issue, out of Draft, the tester's test unchanged on it.
func TestPairTesterToDeveloper(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers("developer-eventbus-fix.yaml"))
	mr := p.toDeveloperRequest()
	if got := p.chain(); !slices.Equal(got, []string{"product-owner", "reviewer", "tester", "developer"}) {
		t.Errorf("roles asked %v, want the product owner, the reviewer, the tester, the developer", got)
	}
	if !strings.Contains(p.taskOf("developer", 1), "test_wrap") {
		t.Errorf("the developer's task names no Wrap test to make green")
	}
	tester, dev := "origin/workline/tester/issue-18", "origin/"+mr.Branch
	if cmd := exec.Command("git", "-C", p.w.repo, "merge-base", "--is-ancestor", tester, dev); cmd.Run() != nil {
		t.Errorf("the developer's branch %s does not start from the tester's", mr.Branch)
	}
	if a, b := p.git("rev-parse", tester+":"+testFile), p.git("rev-parse", dev+":"+testFile); a != b {
		t.Errorf("the tester's test changed on the developer's branch: %s, was %s", b, a)
	}
	if !strings.Contains(p.git("show", dev+":DomoticsCore-Core/include/DomoticsCore/EventBus.h"), "subs_.count(id)") {
		t.Errorf("the developer's fix is not on its branch")
	}
	if m := closes.FindStringSubmatch(mr.Body); m == nil || m[1] != "18" || mr.Draft || mr.Closed {
		t.Errorf("the pull request must close #18, out of Draft: draft %v closed %v\n%s", mr.Draft, mr.Closed, mr.Body)
	}
	if c := strings.Join(comments(*mr), "\n"); !strings.Contains(c, "workline:sticky=developer/code") || !strings.Contains(c, `"result":"green"`) {
		t.Errorf("the developer's record says no green proof:\n%s", c)
	}
	if is := p.item(); !hasLabel(is, "workline:developing") {
		t.Errorf("the issue is not the developer's: %v", is.Labels)
	}
}

// TestPairTesterAnswerAsKeptDoesNotStall: the tester's answer as the
// trial kept it says Normal use needs no new test in a note, not in a
// covers entry. The chain does not stall on it: the issue reaches the
// developer, the tester asked at most twice. Whether the note is refused
// and asked again, or taken, is step 3's (inventory T3, cut the block):
// either passes.
func TestPairTesterAnswerAsKeptDoesNotStall(t *testing.T) {
	answers := eventBusAnswers()
	answers["tester"] = []string{"tester-eventbus-wrap-as-kept.yaml", "tester-eventbus-wrap.yaml"}
	p := newPair(t, chainConfig, eventBusIssue(), answers)
	p.until(5, "ready", isReady)
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if n := p.count("tester"); n == 2 && !strings.Contains(p.taskOf("tester", 2), "Normal use") {
		t.Errorf("the tester asked again without what its answer lacked:\n%s", p.taskOf("tester", 2))
	}
	if d := p.testerDraft(); d == nil || !d.Draft {
		t.Errorf("no tester's Draft: %+v", d)
	}
}
