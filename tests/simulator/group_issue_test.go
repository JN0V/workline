package simulator

import (
	"slices"
	"strings"
	"testing"
)

// TestGroupIssueAnswersAsAgentsWriteThem: the issue from the product
// owner to the developer's pull request, each answer in a shape the
// trial's agents wrote theirs: the product owner's fenced in ```yaml, the
// spec reviewer's empty list fenced, the tester's after a line of prose,
// the developer's after closing words and markdown bullets. Each role is
// asked once: an answer's shape around its list is never a re-ask.
func TestGroupIssueAnswersAsAgentsWriteThem(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), map[string][]string{
		"product-owner": {"product-owner-eventbus-fenced.yaml"},
		"reviewer":      {"reviewer-spec-clean-fenced.yaml"},
		"tester":        {"tester-eventbus-wrap-prose.yaml"},
		secondReader:    {"second-reader-no-objection.yaml"},
		"judge":         {"judge-red-on-then.yaml"},
		"developer":     {"developer-eventbus-fix-prose.yaml"},
	})
	mr := p.toDeveloperRequest()
	if got, want := p.chain(), []string{"product-owner", "reviewer", "tester", "developer"}; !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v: each once", got, want)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if !strings.Contains(p.git("show", "origin/"+mr.Branch+":DomoticsCore-Core/include/DomoticsCore/EventBus.h"), "subs_.count(id)") {
		t.Errorf("the developer's fix is not on its branch")
	}
	if !strings.Contains(p.git("show", "origin/workline/tester/issue-18:"+testFile), "void test_wrap(void)") {
		t.Errorf("the Wrap test is not on the tester's branch")
	}
}

// TestGroupIssueSecondReaderTightensTheTest: the product owner readies
// the issue, the spec reviewer finds nothing, and the tester's first Wrap
// test is weak: red on the base, but a fix that only skips 0 passes it.
// Its second reader objects, naming that fix; the tester answers again,
// its second test not read a second time, as the conformance case
// second-reader-objection-tightens-a-test; the Draft holds that test,
// which checks the first handler survives. The issue is then ready for
// the developer.
func TestGroupIssueSecondReaderTightensTheTest(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), map[string][]string{
		"product-owner": {"product-owner-eventbus.yaml"},
		"reviewer":      {"reviewer-spec-clean-eventbus.yaml"},
		"tester":        {"tester-eventbus-wrap-weak.yaml", "tester-eventbus-wrap.yaml"},
		secondReader:    {"second-reader-objects-skip-zero.yaml"},
		"judge":         {"judge-red-on-then.yaml", "judge-red-on-then.yaml"},
	})
	p.until(5, "ready", isReady)
	if got, want := p.chain(), []string{"product-owner", "reviewer", "tester", "tester"}; !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v: the tester again on the objection", got, want)
	}
	if n := p.count(secondReader); n != 1 {
		t.Errorf("the second reader asked %d times, want once: its objection is answered once", n)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if task := p.taskOf("tester", 2); !strings.Contains(task, "only skips 0") {
		t.Errorf("the tester's second task holds no objection:\n%s", task)
	}
	test := p.git("show", "origin/workline/tester/issue-18:"+testFile)
	if !strings.Contains(test, "first == 1") || strings.Contains(test, "the wrap hands out no 0") {
		t.Errorf("the Draft does not hold the tightened test:\n%s", test)
	}
}
