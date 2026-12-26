package tester

// Which test covers which scenario, as the agent declares it (ADR-0065,
// change 4): an entry for every scenario of the issue, its tests' ids or
// a reason none can check it. The engine guesses nothing from a test's
// name: it finds each declared id among the tests the red proof found
// new, a report's, or, its build broken on the base, one a test file of
// the change declares, or the file alone when no test-name names them.

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JN0V/workline/internal/base/gitcmd"
	"github.com/JN0V/workline/internal/base/intent"
	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// CoversKind is the intention the tester's agent declares a scenario's
// tests with: read by post, never applied.
const CoversKind = "covers"

// declared is the agent's word on one scenario: the ids of the tests that
// check it, or why none can.
type declared struct {
	Scenario string
	Tests    []string
	Reason   string
}

// coversOf reads the agent's covers entries; an entry it cannot read is
// a finding, the answer's to mend.
func coversOf(intents []intent.Intention) ([]declared, []verdict.Finding) {
	var out []declared
	var bad []verdict.Finding
	for i, in := range intents {
		if in.Kind != CoversKind {
			continue
		}
		m, ok := in.Value.(map[string]any)
		sc, _ := m["scenario"].(string)
		if !ok || strings.TrimSpace(sc) == "" {
			bad = append(bad, verdict.Finding{Rule: "covers-unreadable", Where: fmt.Sprintf("covers %d", i+1),
				Message: "a covers entry is `{scenario: <its name>, tests: [<test id>, …]}`, or `{scenario: <its name>, reason: <why it needs no new test, in your words>}`"})
			continue
		}
		c := declared{Scenario: strings.TrimSpace(sc)}
		switch t := m["tests"].(type) {
		case string:
			c.Tests = []string{t}
		case []any:
			for _, x := range t {
				c.Tests = append(c.Tests, fmt.Sprint(x))
			}
		}
		c.Tests = slices.DeleteFunc(c.Tests, func(s string) bool { return strings.TrimSpace(s) == "" })
		for k, s := range c.Tests {
			c.Tests[k] = strings.Trim(strings.TrimSpace(s), "`")
		}
		c.Reason, _ = m["reason"].(string)
		c.Reason = strings.TrimSpace(c.Reason)
		out = append(out, c)
	}
	return out, bad
}

// sameScenario says whether an entry names the scenario: its name as the
// issue writes it, its case and the bold or colon around it aside.
func sameScenario(entry, name string) bool {
	return strings.EqualFold(scenarioName(entry), scenarioName(name))
}

// scenarioName is a scenario's name without the bold or colon around it.
func scenarioName(s string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.Trim(strings.TrimSpace(s), "*`"), ":"))
}

// matched is the scenario an entry names: the one it names exactly first,
// so two scenarios differing only in case each keep their entries; else
// the first sameScenario finds; -1 for none.
func matched(entry string, scenarios []worktext.Scenario) int {
	if i := slices.IndexFunc(scenarios, func(sc worktext.Scenario) bool { return scenarioName(sc.Name) == scenarioName(entry) }); i >= 0 {
		return i
	}
	return slices.IndexFunc(scenarios, func(sc worktext.Scenario) bool { return sameScenario(entry, sc.Name) })
}

// held holds the entries to the issue's scenarios: tested, the ids each
// declares; said, the reason of each no test can check; the findings of
// a scenario with no entry, an entry naming none, or one with neither
// tests nor reason, each the answer's to mend.
func held(covers []declared, scenarios []worktext.Scenario) (tested map[string][]string, said map[string]string, findings []verdict.Finding) {
	tested, said = map[string][]string{}, map[string]string{}
	for _, c := range covers {
		i := matched(c.Scenario, scenarios)
		switch {
		case i < 0:
			var names []string
			for _, sc := range scenarios {
				names = append(names, sc.Name)
			}
			findings = append(findings, verdict.Finding{Rule: "covers-unknown-scenario", Where: c.Scenario,
				Message: "a covers entry names no scenario of the issue: give each its name as the issue writes it, one of " + strings.Join(names, ", ")})
		case len(c.Tests) > 0:
			name := scenarios[i].Name
			for _, t := range c.Tests {
				if !slices.Contains(tested[name], t) {
					tested[name] = append(tested[name], t)
				}
			}
		case c.Reason != "":
			if _, ok := said[scenarios[i].Name]; !ok {
				said[scenarios[i].Name] = c.Reason
			}
		default:
			findings = append(findings, verdict.Finding{Rule: "covers-empty", Where: scenarios[i].Name,
				Message: "its covers entry names no test and gives no reason: name the tests that check it, or say why it needs no new test"})
		}
	}
	for _, sc := range scenarios {
		if _, ok := tested[sc.Name]; ok {
			delete(said, sc.Name)
			continue
		}
		if _, ok := said[sc.Name]; ok {
			continue
		}
		if slices.ContainsFunc(findings, func(f verdict.Finding) bool { return f.Where == sc.Name }) {
			continue
		}
		findings = append(findings, verdict.Finding{Rule: "scenario-without-test", Where: sc.Name,
			Message: "no covers entry for this scenario: declare the tests that check it, `- covers: {scenario: " + sc.Name +
				", tests: [<test id>]}`, or why it needs no new test, `reason:` in place of `tests:`; one test may cover several scenarios"})
	}
	return tested, said, findings
}

// declaredIn is the new tests a declared id is, among those the red proof
// found (newTests) in the test files the change writes (written):
//   - a report's id: itself, or one it ends as a whole dotted part
//     (`CartTest.addsItem` for `shop.CartTest.addsItem`, `test_x` for
//     `tests.test_x`), its parameters aside (`test_x` for every row of
//     `tests.test_x[1]`, `addsItem` for `CartTest.addsItem(int)[1]`), or
//     the tail of a subtest's path in whole parts (`developer/a-case` or
//     `a-case` for `pkg.TestConformance/developer/a-case`: wl-2645's
//     held-out run, refused three times on such ids);
//   - file:name, a test its file declares, its build broken on the base:
//     that id, its name, an id holding the name qualified by the file
//     (`CartTest.addsItem` for `src/test/CartTest.kt:addsItem`), or the
//     file, each test it declares;
//   - a file the change adds, its build broken on the base and its
//     ecosystem naming no test (the generic pack's): that file, or a
//     test of it as file:name, the file alone proven (#1293).
//
// An id the whole id of none and the tail of two tests or more names none
// of them: those are its others, the agent's to tell apart.
func declaredIn(id string, newTests, written []string) (found, others []string) {
	id = strings.TrimSuffix(id, "()")
	var exact, tails []string
	for _, t := range newTests {
		if slices.Contains(written, t) {
			if id == t || strings.HasPrefix(id, t+":") {
				exact = append(exact, t)
			}
			continue
		}
		if file, name, ok := fileNamed(t, written); ok {
			switch {
			case id == t:
				exact = append(exact, t)
			case id == file:
				exact = append(exact, t) // the file's tests, each
			case id == name || namedAs(id, name, file):
				tails = append(tails, t)
			}
			continue
		}
		b := testmark.Bare(t)
		switch {
		case id == t || id == b:
			exact = append(exact, t)
		case strings.HasSuffix(b, "."+id) || strings.HasSuffix(t, "."+id) || strings.HasSuffix(b, "/"+id):
			tails = append(tails, t)
		}
	}
	if len(exact) > 0 {
		return exact, nil
	}
	var tests []string
	for _, t := range tails {
		if b := testmark.Bare(t); !slices.Contains(tests, b) {
			tests = append(tests, b)
		}
	}
	if len(tests) > 1 {
		return nil, tests
	}
	return tails, nil
}

// fileNamed splits a new test named from its file, file:name, the file
// one the change writes.
func fileNamed(t string, written []string) (file, name string, ok bool) {
	i := strings.LastIndex(t, ":")
	if i <= 0 || t[i+1:] == "" || !slices.Contains(written, t[:i]) {
		return "", "", false
	}
	return t[:i], t[i+1:], true
}

// found holds each scenario's declared ids to the new tests: matched, the
// tests each scenario is proven by; the findings of an id found nowhere,
// or the tail of several tests, the answer's to mend, asked again.
func found(tested map[string][]string, scenarios []worktext.Scenario, newTests, written []string) (matched map[string][]string, findings []verdict.Finding) {
	matched = map[string][]string{}
	for _, sc := range scenarios {
		for _, id := range tested[sc.Name] {
			ids, others := declaredIn(id, newTests, written)
			if len(others) > 0 {
				findings = append(findings, verdict.Finding{Rule: "declared-test-ambiguous", Where: sc.Name,
					Message: fmt.Sprintf("`%s`, declared for this scenario, ends several new tests (%s): declare the one meant by a longer id, its module or class too", id, codes(others))})
				continue
			}
			if len(ids) == 0 {
				findings = append(findings, verdict.Finding{Rule: "declared-test-missing", Where: sc.Name,
					Message: fmt.Sprintf("`%s`, declared for this scenario, is none of the new tests red on the base (%s), nor of the test files written: "+
						"declare it as the project's test report names it, its class and name dot-joined, or its name alone, a subtest by its path; a test file named here alone, by its path", id, sample(newTests))})
				continue
			}
			for _, t := range ids {
				if !slices.Contains(matched[sc.Name], t) {
					matched[sc.Name] = append(matched[sc.Name], t)
				}
			}
		}
	}
	return matched, findings
}

// answerMends are the rules of the covers entries, and a test's line
// changed, the answer's to mend: asked again with them before any block.
var answerMends = map[string]bool{"scenario-without-test": true, "covers-unreadable": true, "covers-unknown-scenario": true, "covers-empty": true, "test-line-changed": true}

// coversRules are the findings on the agent's declaration alone, its word
// on which test covers which scenario: asked again once, then never a
// block (principle 15, a guess may only pass; ADR-0078's 2026-12-13
// amendment, decision 16): the Draft opens, each such scenario listed as
// not declared, for the person who accepts the pull request that builds
// it.
var coversRules = map[string]bool{"scenario-without-test": true, "covers-unreadable": true, "covers-unknown-scenario": true, "covers-empty": true,
	"declared-test-missing": true, "declared-test-ambiguous": true}

// undeclaredOf turns the findings on the declaration into the scenarios
// they leave with no test, each with the fact said, and the findings as
// warnings: a scenario an entry names, or the issue's whose entry is
// missing; an entry naming no scenario only warns. A scenario some of
// whose declared tests were found stays proven by those.
func undeclaredOf(findings []verdict.Finding, scenarios []worktext.Scenario, tested map[string][]string) (map[string]string, []verdict.Finding) {
	undeclared := map[string]string{}
	var warned []verdict.Finding
	for _, f := range findings {
		f.Level = "warn"
		f.Message += "; not asked again: the Draft lists it as not declared"
		warned = append(warned, f)
		i := slices.IndexFunc(scenarios, func(sc worktext.Scenario) bool { return sc.Name == f.Where })
		if i < 0 || len(tested[f.Where]) > 0 {
			continue
		}
		if why, ok := undeclared[f.Where]; ok {
			undeclared[f.Where] = why + "; " + f.Message
		} else {
			undeclared[f.Where] = "not declared: " + f.Message
		}
	}
	return undeclared, warned
}

// askedBefore says whether an answer of this run was refused already:
// the engine keeps each as out/refused-N.yaml, N from 1. refused-0.yaml
// is the first answer its second reader objected to: no refusal, the
// agent never told of a covers miss by it.
func askedBefore(runDir string) bool {
	m, _ := filepath.Glob(filepath.Join(runDir, "out", "refused-*.yaml"))
	return slices.ContainsFunc(m, func(f string) bool { return filepath.Base(f) != "refused-0.yaml" })
}

// recovered keeps the record's covers true once files are rewritten on an
// objection: a covers entry of the answer for a scenario of the record
// names its tests now, each found among the rewrite's new tests; every
// scenario keeps those of its ids the record still holds. Why the rewrite
// is refused, "" when it is not: an id declared and not found, or a
// scenario left with none of its tests. A record with no covers, written
// before, has none to keep; one whose test ids its run lost keeps them.
func (r *draftRecord) recovered(intents []intent.Intention, newTests []string, files ...string) string {
	var names []string
	for _, sc := range r.Scenarios {
		names = append(names, sc.Name)
	}
	for sc := range r.Covers {
		if !slices.Contains(names, sc) {
			names = append(names, sc)
		}
	}
	entries, _ := coversOf(intents)
	now := map[string][]string{}
	for _, c := range entries {
		i := slices.IndexFunc(names, func(n string) bool { return sameScenario(c.Scenario, n) })
		if i < 0 {
			continue
		}
		scenario := names[i]
		for _, id := range c.Tests {
			ids, others := declaredIn(id, newTests, files)
			if len(others) > 0 {
				return fmt.Sprintf("`%s`, declared for %s, ends several of the rewrite's tests (%s): declare the one meant by a longer id", id, scenario, codes(others))
			}
			if len(ids) == 0 {
				return fmt.Sprintf("`%s`, declared for %s, is none of the rewrite's tests red on the base (%s)", id, scenario, sample(newTests))
			}
			now[scenario] = append(now[scenario], ids...)
		}
	}
	if len(r.Covers) == 0 && len(now) == 0 {
		return ""
	}
	covers := map[string][]string{}
	for sc, ids := range r.Covers {
		kept := ids
		if r.Tests != nil {
			kept = slices.DeleteFunc(slices.Clone(ids), func(t string) bool { return !slices.Contains(r.Tests, t) })
		}
		if len(ids) > 0 && len(kept) == 0 && len(now[sc]) == 0 {
			return fmt.Sprintf("the rewrite drops %s, declared for %s, and no covers entry names the tests that cover it now: "+
				"`- covers: {scenario: %s, tests: [<test id>]}`", codes(ids), sc, sc)
		}
		covers[sc] = kept
	}
	for sc, ids := range now {
		covers[sc] = slices.Compact(slices.Sorted(slices.Values(append(covers[sc], ids...))))
	}
	r.Covers = covers
	// A scenario a test covers now is no longer unproven.
	r.Unproven = slices.DeleteFunc(r.Unproven, func(u testmark.Unproven) bool { return len(covers[u.Scenario]) > 0 })
	return ""
}

// reasons are the reasons the covers entries give, each its scenario's
// name first: an answer with no test says why by them too.
func reasons(intents []intent.Intention) []string {
	entries, _ := coversOf(intents)
	var out []string
	for _, c := range entries {
		if len(c.Tests) == 0 && c.Reason != "" {
			out = append(out, c.Scenario+": "+c.Reason)
		}
	}
	return out
}

// keptPrefix opens the reason of a scenario kept as it is today. Beside
// its tests, it makes them guards: green on the base, as they must be.
const keptPrefix = "kept as today"

// guardsOf are the tests the covers entries declare as guards, those of
// a scenario kept as today, its reason saying so, and those scenarios.
// A test another scenario's entry declares too is no guard: it must be
// red for that one.
func guardsOf(covers []declared) (ids, scenarios []string) {
	for _, c := range covers {
		if c.kept() && len(c.Tests) > 0 {
			scenarios = append(scenarios, c.Scenario)
			ids = append(ids, slices.DeleteFunc(slices.Clone(c.Tests), func(id string) bool {
				return slices.ContainsFunc(covers, func(o declared) bool { return !o.kept() && slices.Contains(o.Tests, id) })
			})...)
		}
	}
	return ids, scenarios
}

// kept says whether the entry's scenario is one kept as today.
func (c declared) kept() bool { return strings.HasPrefix(strings.ToLower(c.Reason), keptPrefix) }

// guardsFrozen are the record's guards, which an answer keeps with no word
// on them: the tests of each scenario whose every test, run as frozen,
// passes on the base (accepted so, they are guards: a scenario green there
// and not kept as today is never in Covers). Not one that another scenario
// needs red, nor one an entry of the answer gives another scenario; none
// once another changed a frozen file.
func (r draftRecord) guardsFrozen(repo string, entries []declared, s Settings) []string {
	head, err := gitcmd.Output(repo, "rev-parse", "--verify", "HEAD")
	if err != nil || len(r.Covers) == 0 || os.Getenv("WORKLINE_JUDGED") == "answered" || guard(repo, r, 0).Status != verdict.Pass {
		return nil // answered: the proof is made, its guards read
	}
	frozen, f := run(repo, r.Base, r.files(), strings.TrimSpace(head), s, "on the base with the tests as frozen")
	if f != nil {
		fmt.Fprintln(os.Stderr, "tester: the guards frozen are not known, the tests as frozen did not run on the base:", f.Message)
		return nil
	}
	var ids []string
	not := map[string]bool{}
	for _, tests := range r.Covers {
		red := slices.ContainsFunc(tests, func(id string) bool { res, ok := frozen.results[id]; return !ok || res != passed })
		for _, id := range tests {
			ids, not[id] = append(ids, id), not[id] || red
		}
	}
	for _, e := range entries {
		for _, t := range e.Tests {
			found, _ := declaredIn(t, r.Tests, r.files())
			for _, id := range found {
				own := slices.ContainsFunc(slices.Collect(maps.Keys(r.Covers)), func(sc string) bool { return sameScenario(e.Scenario, sc) && slices.Contains(r.Covers[sc], id) })
				not[id] = not[id] || !own && !e.kept()
			}
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(slices.DeleteFunc(ids, func(id string) bool { return not[id] }))))
}

// guardsSaid is the reply's lines on a rewrite's frozen guards, kept or changed.
func guardsSaid(proof verdict.Verdict) (said string) {
	for _, f := range proof.Findings {
		if f.Rule == "guard-frozen" {
			said += "\n\n`" + f.Where + "`: " + f.Message
		}
	}
	return said
}

// unprovenScenarios are the issue's scenarios, in its order, that no test
// proves, each with its reason: said rather than tested, or not proven
// (not declared, its tests green on the base), the fact said.
func unprovenScenarios(t task, said, undeclared map[string]string) []testmark.Unproven {
	var out []testmark.Unproven
	for _, sc := range t.Scenarios {
		if n, ok := said[sc.Name]; ok {
			out = append(out, testmark.Unproven{Scenario: sc.Name, Why: strings.Join(strings.Fields(n), " ")})
		} else if n, ok := undeclared[sc.Name]; ok {
			out = append(out, testmark.Unproven{Scenario: sc.Name, Why: strings.Join(strings.Fields(n), " ")})
		}
	}
	return out
}

// A Validation in prose (ADR-0078, decision 14): the issue names no
// scenario, the agent reads it whole and names those it tests, each by
// its covers entry. Those names are the scenarios the Draft, its record
// and the Verification hold, as a person's named ones would be.

// namedScenarios are the scenarios the covers entries name, in their
// order, each once, its case aside.
func namedScenarios(covers []declared) []worktext.Scenario {
	var out []worktext.Scenario
	for _, c := range covers {
		name := scenarioName(c.Scenario)
		if name == "" || slices.ContainsFunc(out, func(sc worktext.Scenario) bool { return sameScenario(sc.Name, name) }) {
			continue
		}
		out = append(out, worktext.Scenario{Name: name})
	}
	return out
}

// unnamed is the finding of tests written for a Validation in prose with
// no covers entry naming a scenario: the answer's to mend, asked again.
func unnamed(issue int) verdict.Finding {
	return verdict.Finding{Rule: "scenario-without-test", Where: fmt.Sprintf("#%d", issue),
		Message: "the issue's " + worktext.Name(worktext.Validation) + " is prose and names no scenario: name each scenario your tests check, " +
			"a covers entry each, `- covers: {scenario: <its name, yours>, tests: [<test id>]}`, or why one needs no new test, `reason:` in place of `tests:`"}
}
