package tester

import (
	"fmt"
	"strings"

	"github.com/JN0V/workline/internal/base/verdict"
)

// fitTask is the task build gives with code-lines-max lines of code;
// lines are the lines of code it was built with. Past the tester's
// context budget, the engine reads it in parts: the code is never shrunk
// to fit the budget.
func fitTask(s Settings, build func(Settings) string) (task string, lines int) {
	lines = s.CodeLinesMax
	if lines <= 0 {
		lines = 1500
	}
	return build(s), lines
}

// sayCuts says, for the person, what the task built with lines of code
// cut of the code the issue names (#1159): cuts, as writeCode gave them,
// and left, what the picker's own bounds left out.
func sayCuts(runDir string, lines int, cuts []string, left string) error {
	if left != "" { // the picker's fixed bounds: no setting to raise
		if err := verdict.SayCut(runDir, "the code given to the tester's agent leaves out "+left); err != nil {
			return err
		}
	}
	if len(cuts) == 0 {
		return nil
	}
	return verdict.SayCut(runDir, fmt.Sprintf("the code given to the tester's agent is cut past code-lines-max (%d lines): %s; raise %s",
		lines, strings.Join(cuts, "; "), verdict.Setting("tester", "code-lines-max")))
}
