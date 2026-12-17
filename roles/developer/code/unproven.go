package developer

// The scenarios the tester said no test proves, as its pull request lists
// them under `## Unproven` for the person who accepts it.

import (
	"github.com/JN0V/workline/internal/line/issue/devmark"
	"github.com/JN0V/workline/internal/line/issue/testmark"
)

// UnprovenHeading heads the scenarios the tester said no test proves, on
// its pull request: the person who accepts it weighs them there.
const UnprovenHeading = "Unproven"

const unprovenLead = "Scenarios of the issue no test proves, as the tester said, each with its reason: the person who accepts this pull request weighs each."

// unprovenLines are the scenarios its pull request lists, inert: a
// name's @ pings no one.
func unprovenLines(us []testmark.Unproven) []string {
	var out []string
	for _, u := range us {
		l := "- **" + devmark.InertLine(u.Scenario) + "**"
		if u.Why != "" {
			l += ": " + devmark.InertLine(u.Why)
		}
		out = append(out, l)
	}
	return out
}
