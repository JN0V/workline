package simulator

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// mqttIssue is the trial copy's #36 (DomoticsCore #146) as a person puts
// it on the line (traces/trial-36.json): its Need and Validation as
// written, no Scope yet.
func mqttIssue() forge.FakeItem {
	return forge.FakeItem{ID: 146, Title: "MQTT: what a dropped link still gets wrong", Author: "JN0V", Insider: true,
		Body: "## Need\n\nOperators and components that watch the MQTT link need it reported truthfully. " +
			"Today `resetReconnect()` can leave every subscriber believing the link is up, and a dropped link leaves no trace in the statistics.\n\n" +
			"## Validation\n\n" +
			"- **Silent reset:** Given a connected MQTT component, When `resetReconnect()` is called, Then subscribers get `mqtt/disconnected` before any later `mqtt/connected`.\n" +
			"- **Link flap:** Given a connected component whose link drops and returns twice, When I read the statistics, Then they show two losses.\n" +
			"- **Frozen uptime:** Given a dropped link, When I read the statistics during the outage, Then the uptime no longer reads as live.\n"}
}

// needsTests: the issue handed to the tester.
func needsTests(is forge.FakeItem) bool { return hasLabel(is, "workline:needs-tests") }

// TestPairProductOwnerToSpecReviewer: the product owner refines the
// issue and marks it ready; the spec reviewer reads it in the same step,
// on the body the product owner wrote, finds nothing, and the issue goes
// to the tester.
func TestPairProductOwnerToSpecReviewer(t *testing.T) {
	p := newPair(t, chainConfig, mqttIssue(), map[string][]string{
		"product-owner": {"product-owner-scope.yaml"},
		"reviewer":      {"reviewer-clean.yaml"},
	})
	is := p.until(3, "needs-tests", needsTests)
	if got := p.chain(); !slices.Equal(got, []string{"product-owner", "reviewer"}) {
		t.Errorf("roles asked %v, want the product owner then the reviewer", got)
	}
	if !p.asked("product-owner", 1) || !p.asked("reviewer", 1) {
		t.Errorf("the reviewer did not read the spec in the product owner's step: %+v", p.agent.calls)
	}
	// It read the body the product owner wrote, its Scope in it.
	if task := p.taskOf("reviewer", 1); !strings.Contains(task, "has no field that counts lost links") {
		t.Errorf("the reviewer's task holds no Scope the product owner wrote:\n%s", task)
	}
	r := p.specReview(is)
	if r == nil || r.Open != 0 || r.Body == "" {
		t.Errorf("the spec review recorded: %+v, want a whole review with nothing open", r)
	}
	if hasLabel(is, "workline:to-refine") {
		t.Errorf("still in refine: %v", is.Labels)
	}
}

// TestPairSpecFindingRewriteClean: the spec reviewer finds the Scope
// naming a file for a leftover the issue does not decide (trial-36);
// the product owner is due again, its task holds the finding, it
// rewrites the Scope; the reviewer reads it again, clean, and the issue
// goes to the tester. No third call of either. How a finding is checked
// (a judge each today) is step 3's to change: not asserted.
func TestPairSpecFindingRewriteClean(t *testing.T) {
	p := newPair(t, chainConfig, mqttIssue(), map[string][]string{
		"product-owner": {"product-owner-scope.yaml", "product-owner-scope-rewrite.yaml"},
		"reviewer":      {"reviewer-scope-outside.yaml", "reviewer-clean.yaml"},
		"judge":         {"judge-yes.yaml"},
	})
	// The finding recorded, the issue held in refine, the product owner due.
	is := p.until(2, "the finding recorded", func(is forge.FakeItem) bool {
		r, _ := record.ReadSpecReview(comments(is))
		return r != nil && r.Open == 1
	})
	if r := p.specReview(is); !slices.Equal(r.In, []string{"Scope"}) || !hasLabel(is, "workline:to-refine") {
		t.Fatalf("the finding: %+v, labels %v; want one open on the Scope, the issue in refine", r, is.Labels)
	}
	is = p.until(3, "needs-tests", needsTests)
	want := []string{"product-owner", "reviewer", "product-owner", "reviewer"}
	if got := p.chain(); !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v", got, want)
	}
	if len(p.agent.unexpected) > 0 {
		t.Errorf("roles asked past their answers: %v", p.agent.unexpected)
	}
	if task := p.taskOf("product-owner", 2); !strings.Contains(task, "The Scope names a HomeAssistant change") {
		t.Errorf("the product owner's second task holds no finding:\n%s", task)
	}
	if strings.Contains(is.Body, "HomeAssistant.h") {
		t.Errorf("the rewrite is not in the body:\n%s", is.Body)
	}
	if r := p.specReview(is); r == nil || r.Open != 0 {
		t.Errorf("the finding is not closed in the record: %+v", r)
	}
}

// TestPairSpecStaleFindingDoesNotStall: after the rewrite, the reviewer
// repeats its finding on the line just taken out (invented, an imperfect
// answer). The chain does not stall on it: the issue reaches the tester,
// the product owner asked again at most once, with the finding in its
// task. Whether the stale finding is dropped or answered is step 3's
// (inventory R12 to R14): either passes.
func TestPairSpecStaleFindingDoesNotStall(t *testing.T) {
	p := newPair(t, chainConfig, mqttIssue(), map[string][]string{
		"product-owner": {"product-owner-scope.yaml", "product-owner-scope-rewrite.yaml", "product-owner-ready.yaml"},
		"reviewer":      {"reviewer-scope-outside.yaml", "reviewer-on-fixed-section.yaml", "reviewer-clean.yaml"},
		"judge":         {"judge-yes.yaml", "judge-yes.yaml"},
	})
	p.until(6, "needs-tests", needsTests)
	if len(p.agent.unexpected) > 0 {
		t.Errorf("roles asked past their answers: %v", p.agent.unexpected)
	}
	if p.count("product-owner") == 3 && !strings.Contains(p.taskOf("product-owner", 3), "The Scope names a HomeAssistant change") {
		t.Errorf("the product owner asked again without the finding:\n%s", p.taskOf("product-owner", 3))
	}
}

// TestPairSpecLackReachesProductOwner: the reviewer finds what the spec
// lacks (the trial's uptime check), which has nothing to quote. Step 3's
// expectation (inventory R14, to the prompt: exempt what the spec
// lacks): the finding reaches the product owner's next task. Today it is
// dropped as quoting no cause.
func TestPairSpecLackReachesProductOwner(t *testing.T) {
	t.Skip("red: #2890")
	p := newPair(t, chainConfig, mqttIssue(), map[string][]string{
		"product-owner": {"product-owner-scope-rewrite.yaml", "product-owner-ready.yaml"},
		"reviewer":      {"reviewer-no-quote.yaml", "reviewer-clean.yaml"},
		"judge":         {"judge-yes.yaml"},
	})
	p.until(3, "the product owner asked again", func(forge.FakeItem) bool { return p.count("product-owner") == 2 })
	if task := p.taskOf("product-owner", 2); !strings.Contains(task, "Nothing says what the uptime reads during an outage") {
		t.Errorf("the product owner's second task holds no finding on what the spec lacks:\n%s", task)
	}
}

// TestPairSpecParaphrasedQuoteReachesProductOwner: the product owner
// refines the MQTT issue; the spec reviewer finds its Scope names a
// HomeAssistant change the issue leaves undecided, an Important, but
// quotes the issue's line reworded, not verbatim. Step 3's expectation
// (inventory R13, R14, to the prompt): the finding reaches the product
// owner's next task, which takes the file out; the issue goes to the
// tester after. Today it is dropped as founded on nothing in the issue,
// said as a warning, and the issue goes to the tester with the file in
// its Scope.
func TestPairSpecParaphrasedQuoteReachesProductOwner(t *testing.T) {
	t.Skip("red: issues/spec-finding-paraphrased-quote-dropped.md (draft)")
	p := newPair(t, chainConfig, mqttIssue(), map[string][]string{
		"product-owner": {"product-owner-scope.yaml", "product-owner-scope-rewrite.yaml"},
		"reviewer":      {"reviewer-scope-paraphrased.yaml", "reviewer-clean.yaml"},
		"judge":         {"judge-yes.yaml"},
	})
	is := p.until(4, "needs-tests", needsTests)
	if got, want := p.chain(), []string{"product-owner", "reviewer", "product-owner", "reviewer"}; !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v", got, want)
	}
	if p.count("product-owner") > 1 && !strings.Contains(p.taskOf("product-owner", 2), "The Scope names a HomeAssistant change") {
		t.Errorf("the product owner's second task holds no finding:\n%s", p.taskOf("product-owner", 2))
	}
	if strings.Contains(is.Body, "HomeAssistant.h") {
		t.Errorf("the issue went to the tester with the HomeAssistant file in its Scope:\n%s", is.Body)
	}
}
