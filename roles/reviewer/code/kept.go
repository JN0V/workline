package reviewer

// A task that keeps the behaviour (docs/adr/0073-a-task-that-changes-no-behaviour-may-merge-alone.md): where the project lets a
// task merge alone (`merge: {autonomy: normal, alone: [task]}`), the
// reviewer asks the judge, once a run its lenses read, whether the whole
// change keeps the behaviour: no public interface, toolchain, build
// platform, nor chosen limit or value changed. A yes is written on the
// summary, by head, for `workline follow`; a no, unsure, or no answer,
// said, writes none: the task waits for a person's yes.

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/JN0V/workline/internal/base/reviewmark"
	"github.com/JN0V/workline/internal/line/issue/record"
)

const keptKey = "kept"

// keptAnswer reads the judge's answer: what the summary says of it, the
// head on a yes, "" otherwise, and the answer as the judged record keeps
// it for the auditor's sample, nil when none.
func (st state) keptAnswer(runDir string) (said, head string, judged *reviewmark.Answered) {
	if st.KeptNot != "" {
		return "not asked: " + st.KeptNot + ". It waits for a person's yes.", "", nil
	}
	if !st.Kept {
		return "", "", nil
	}
	a, err := answerIn(filepath.Join(runDir, "in", "judge", keptKey))
	if err != nil || a.Yes == nil || a.Unsure {
		why := a.Error
		if why == "" {
			why = "the judge gave no answer"
		}
		return "not answered (" + why + "). It waits for a person's yes.", "", nil
	}
	why := strings.TrimRight(oneLine(a.Why, 300), ".")
	j := &reviewmark.Answered{Lens: keptKey, Where: st.issueRef(), At: st.Head, Yes: *a.Yes, Finder: a.Author, Judge: a.Model, Title: "the task keeps the behaviour", Why: oneLine(a.Why, 200)}
	if !*a.Yes {
		return fmt.Sprintf("no, the judge (%s): %s. It waits for a person's yes.", a.Model, why), "", j
	}
	return fmt.Sprintf("yes, the judge (%s): %s.", a.Model, why), st.Head, j
}

// issueRef names the task the change closes, `#4`.
func (st state) issueRef() string {
	for _, i := range st.Issues {
		if i.Kind == record.KindTask {
			return i.Ref()
		}
	}
	return ""
}

// keptSaid is the summary comment's section on the judge's answer, and
// the hidden line `workline follow` reads on a yes, above the head the
// summary names (forge.At).
func keptSaid(said string) string {
	if said == "" {
		return ""
	}
	return "**Behaviour kept**, for a task that may merge alone: " + said + "\n\n"
}
