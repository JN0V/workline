package simulator

import (
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
)

// loginRefused is what Claude Code says when the repository's token is wrong.
const loginRefused = "claude failed: Failed to authenticate. API Error: 401 Invalid bearer token"

// TestUnreachableAgentAsksNoOtherAgent: Given an agent that answers 401
// and two issues due for the product owner, When a beat runs, Then it
// asks the agent once, ends blocked-external, and names the 401.
func TestUnreachableAgentAsksNoOtherAgent(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), nil)
	s := p.w.mustRead()
	other := *issueOf(s, 18)
	other.ID = 19
	s.Issues = append(s.Issues, other)
	p.w.write(s)
	p.agent.refuse = loginRefused
	p.tick()
	if n := len(p.agent.calls); n != 1 {
		t.Errorf("the agent asked %d times in the beat, want once: %v", n, p.agent.roles())
	}
	if p.last.Status != verdict.BlockedExternal {
		t.Errorf("status %s, want %s: %s", p.last.Status, verdict.BlockedExternal, p.last.Summary)
	}
	if !slices.ContainsFunc(p.last.Findings, func(f verdict.Finding) bool {
		return f.Rule == "agent-unavailable" && strings.Contains(f.Message, "API Error: 401")
	}) {
		t.Errorf("no finding names the 401: %v", p.last.Findings)
	}
}

// TestUnreachableAgentFixedSecretResumes: Given a beat whose agent
// answered 401, When the secret is set right and the next beat runs, Then
// the line runs as usual: the product owner readies the issue for its
// tests.
func TestUnreachableAgentFixedSecretResumes(t *testing.T) {
	p := newPair(t, chainConfig, eventBusIssue(), eventBusAnswers())
	p.agent.refuse = loginRefused
	p.tick()
	if is := p.item(); !hasLabel(is, "workline:to-refine") {
		t.Fatalf("the beat whose agent answered 401 moved the issue: %v", is.Labels)
	}
	p.agent.refuse = ""
	p.until(2, "needs-tests", needsTests)
	if n := p.count("product-owner"); n != 2 {
		t.Errorf("the product owner asked %d times, want twice: refused, then answered", n)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
}
