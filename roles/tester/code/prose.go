package tester

// A Validation in prose (ADR-0078, decision 14): the issue names no
// scenario, the agent reads it whole and names those it tests, each by
// its covers entry. Those names are the scenarios the Draft, its record
// and the Verification hold, as a person's named ones would be.

import (
	"fmt"
	"slices"

	"github.com/JN0V/workline/internal/base/verdict"
	"github.com/JN0V/workline/internal/base/worktext"
)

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
