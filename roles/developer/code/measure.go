package developer

// The measure of a change to the line's own mechanics (#2530): its pull
// request names, when proposed, the one measure it should move, its value
// now and the direction expected; the auditor reads it again 7 days after
// the merge, from the run history: the auditor that re-checks every role's
// acts (docs/adr/0046-the-auditor-re-checks-every-roles-acts.md), over the
// fixed week in which each decision is proven
// (docs/adr/0077-each-decision-where-it-can-be-proven.md). The list is
// closed: no pull request names another, and no setting changes it.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/kit/devmark"
)

// Measures are the five a change to the line's mechanics may name, and
// none other.
var Measures = []string{"runs a day", "fresh tokens per issue", "rounds", "send-backs", "rate-limit failures"}

// MeasureHeading heads the measure on its pull request's body.
const MeasureHeading = "Measure"

// mechanicsWords say what a change to the line's own mechanics is, as the
// developer's task and the reviewer's spec lens say it.
const mechanicsWords = "the engine's routing, its tick, its gates or the CI templates; not a role's prompt wording"

// measureTask asks a change to the line's mechanics to name its measure.
// It is workline's own repository's policy, whose place is that
// repository's own prompts, not every project's task: it stays here only
// while #2530's frozen acceptance tests look for it in the task, objected to
// (docs/adr/0077-each-decision-where-it-can-be-proven.md, its amendment).
func measureTask() string {
	return "\n## A change to the line's own mechanics: its measure\n\n" +
		"When this issue changes the line's own mechanics (" + mechanicsWords + "), its pull request names the one measure it should move, " +
		"so that it is read again 7 days after its merge and undone if it did not help. " +
		"Write it in the file `" + MeasureFile + "` of your worktree, one line: the measure, one of exactly five (" + strings.Join(Measures, ", ") + "), never another; " +
		"its value now, as the issue or the line's run history gives it, or `unknown`; and the direction expected, up or down. " +
		"For instance: `runs a day: 2535, down`. The engine reads that file, takes it out of your diff and puts it on the pull request. " +
		"An issue that changes none of the line's mechanics writes no such file.\n"
}

// measureRead is the measure its agent named, read from the run's
// folder: "" when none.
func measureRead(runDir string) string {
	data, err := os.ReadFile(filepath.Join(runDir, "out", "measure"))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

// measureNamed is which of the five a measure's line names first: "" when
// none of them.
func measureNamed(line string) string {
	l := strings.ToLower(strings.TrimLeft(line, "-*` "))
	for _, m := range Measures {
		if strings.HasPrefix(l, m) {
			return m
		}
	}
	return ""
}

// measureMax bounds the measure's line on its pull request.
const measureMax = 300

// measureSection is the measure on its pull request's body: as its agent
// named it, or said to be none of the five.
func measureSection(line string) string {
	if line == "" {
		return ""
	}
	if len(line) > measureMax {
		line = strings.ToValidUTF8(line[:measureMax], "") + "…"
	}
	line = devmark.InertText(line) // posted as the developer: it forges no heading and pings no one
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n\n", MeasureHeading)
	if measureNamed(line) == "" {
		fmt.Fprintf(&b, "Its agent named a measure that is none of the five the line reads (%s): a person or the reviewer asks one of them.\n\n", strings.Join(Measures, ", "))
	} else {
		b.WriteString("A change to the line's own mechanics: the one measure it should move, its value now and the direction expected, as its agent named them. " +
			"Named so that it is read again 7 days after the merge, against the spread of the week before.\n\n")
	}
	fmt.Fprintf(&b, "- %s\n", line)
	return b.String()
}
