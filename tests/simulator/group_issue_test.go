package simulator

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/forge"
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

// bootLogIssue is DomoticsCore #167 as the developer read it
// (tests/evaluation/replay/developer/dc-239-adds-the-ascii-test-the-issue-asks.yaml):
// its title, its Need, Verification and Scope, its kind a task. Its
// Validation was a draft with no scenario ("the reporter reads the
// boot-diagnostics log lines and confirms they are ASCII-only"), here
// one named Given / When / Then the tester can cover; its import marker
// and ready label left out, for the product owner to ready it.
func bootLogIssue() forge.FakeItem {
	return forge.FakeItem{ID: 167, Title: "LO-13: Unicode emoji in SystemInfo log message", Author: "JN0V", Insider: true, Labels: []string{"task"},
		Body: "| LO-13 | SI | Unicode emoji in log message (non-ASCII) |\n\n" +
			"Opened from `docs/CODE-ROADMAP.md`, lines 6333 to 6333 by the product-owner role.\n\n" +
			"## Need\n\nWhoever reads logs on the serial console or the RemoteConsole telnet client should get plain ASCII, because a terminal without UTF-8 shows garbage for the emoji.\n\n" +
			"## Validation\n\n- **ASCII boot log:** Given the previous boot ended unexpectedly and a core dump waits, When I read the boot diagnostics' lines on the serial console, Then they hold only ASCII characters.\n\n" +
			"---\n\n## Verification\n\nA check, native test or CI grep, that the DLOG strings in SystemInfo.h contain only ASCII bytes. A boot-diagnostics test could also capture the log line and assert it is ASCII.\n\n" +
			"## Scope\n\nNon-ASCII characters in SystemInfo log messages in initBootDiagnostics(): the warning sign in the 'Previous boot ended unexpectedly' and 'core dump waiting' DLOG_W strings\n"}
}

// bootLog is SystemInfo.h with #167's two warning lines, the sign in
// each: the fixture has no boot diagnostics. DLOG_W is a no-op where the
// logger is not included, so the static gate reads the header alone.
const bootLog = "// SystemInfo's boot diagnostics: what it logs at boot.\n#pragma once\n\n" +
	"#ifndef DLOG_W\n#define DLOG_W(tag, ...) ((void)0)\n#endif\n\n" +
	"namespace DomoticsCore {\n\n" +
	"// initBootDiagnostics logs a warning when the previous boot ended\n// unexpectedly, and when a core dump waits to be read.\n" +
	"inline void initBootDiagnostics(bool unexpected, bool coreDump) {\n" +
	"    if (unexpected) DLOG_W(\"SystemInfo\", \"\u26a0 Previous boot ended unexpectedly\");\n" +
	"    if (coreDump) DLOG_W(\"SystemInfo\", \"\u26a0 core dump waiting\");\n" +
	"}\n\n}  // namespace DomoticsCore\n"

// bootLogLines puts SystemInfo.h on main (bootLog).
func (p *pair) bootLogLines() {
	p.t.Helper()
	file := filepath.Join(p.w.repo, "DomoticsCore-SystemInfo", "include", "DomoticsCore", "SystemInfo.h")
	if err := os.WriteFile(file, []byte(bootLog), 0o644); err != nil {
		p.t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "--no-verify", "-m", "feat(systeminfo): log the boot diagnostics"}, {"push", "-q", "--no-verify", "origin", "main"}} {
		if err := gitIn(p.w.repo, args...); err != nil {
			p.t.Fatal(err)
		}
	}
}

// TestGroupIssueToHeadBootLogASCII: DomoticsCore #167 through the
// issue's line and its pull request's: the product owner readies the
// task; the spec reviewer finds nothing; the tester writes the test its
// Verification asks, red on the base, reading the log strings from
// source; the developer replaces the warning sign; the pull request's
// line, the gate among its steps, passes its head. The issue's title
// holds the roadmap's code, as it did: none reaches a commit.
func TestGroupIssueToHeadBootLogASCII(t *testing.T) {
	p := newPair(t, chainConfig, bootLogIssue(), map[string][]string{
		"product-owner": {"product-owner-systeminfo-ascii.yaml"},
		"reviewer":      {"reviewer-spec-clean-eventbus.yaml", "reviewer-change-clean.yaml"},
		"tester":        {"tester-systeminfo-log-ascii.yaml"},
		secondReader:    {"second-reader-no-objection.yaml"},
		"judge":         {"judge-red-systeminfo-ascii.yaml"},
		"developer":     {"developer-systeminfo-ascii.yaml"},
	})
	p.bootLogLines()
	p.until(5, "ready", isReady)
	d := p.testerDraft()
	if d == nil || !strings.Contains(strings.Join(comments(*d), "\n"), "test_systeminfo_log_ascii.test_boot_log_holds_only_ascii") {
		t.Fatalf("the tester's Draft names no ASCII test red on the base: %+v", d)
	}
	p.until(3, "the developer's pull request", func(forge.FakeItem) bool { return p.developerRequest() != nil })
	mr := p.developerRequest()
	v, ok := p.review()[mr.ID]
	if !ok {
		t.Fatalf("!%d not judged", mr.ID)
	}
	lineRan(t, v, verdict.Pass)
	if got, want := p.chain(), []string{"product-owner", "reviewer", "tester", "developer", "reviewer"}; !slices.Equal(got, want) {
		t.Errorf("roles asked %v, want %v", got, want)
	}
	if len(p.agent.unexpected) > 0 || len(p.agent.errs) > 0 {
		t.Errorf("roles asked past their answers %v, answers refused %v", p.agent.unexpected, p.agent.errs)
	}
	if log := p.git("log", "--format=%s", "origin/main..origin/"+mr.Branch); strings.Contains(log, "LO-13") {
		t.Errorf("the roadmap's code reached a commit:\n%s", log)
	}
}
