package backlog

import (
	"slices"
	"strings"
)

// The kinds of an issue.
const (
	KindBug     = "bug"
	KindFeature = "feature"
	KindTask    = "task"
)

// IssueKinds are the kinds, in the order the act names them.
var IssueKinds = []string{KindBug, KindFeature, KindTask}

// LabelNeedsRepro marks a bug the tester could not reproduce: its test
// passed on the base. Set and cleared by the engine (ADR-0039); past the
// product owner's delay with no answer, the issue is Blocked as "not
// reproduced" (ADR-0060).
const LabelNeedsRepro = "workline:needs-repro"

// NotReproduced opens the reason the line blocks such a bug with.
const NotReproduced = "not reproduced"

// KindLabels are the labels that tell each kind, matched whole, case
// aside; the first of each is the one the product owner sets when the
// project has none of them (`kinds` names the project's own).
var KindLabels = map[string][]string{
	KindBug:     {"bug", "fix", "type::bug", "kind/bug"},
	KindFeature: {"enhancement", "feature", "type::feature", "kind/feature"},
	KindTask:    {"task", "chore", "type::maintenance", "kind/task"},
}

// KindOf is the kind an issue's labels give it, and the label that told
// it: a feature over a bug over a task, on the safe side; "" when none
// says it.
func KindOf(labels []string) (kind, label string) {
	for _, k := range []string{KindFeature, KindBug, KindTask} {
		for _, l := range labels {
			if slices.ContainsFunc(KindLabels[k], func(w string) bool { return strings.EqualFold(w, strings.TrimSpace(l)) }) {
				return k, l
			}
		}
	}
	return "", ""
}
