package record

import (
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/forge"
)

// Modes of an act.
const (
	Act     = "act"
	Propose = "propose"
	Off     = "off"
)

// StateMarker marks the comment holding an issue's state.
func StateMarker(role string) string { return forge.Marker("sticky=" + role + "/state") }

// ReportTitle is the title of the role's report issue.
func ReportTitle(role string) string { return "Backlog — " + strings.ReplaceAll(role, "-", " ") }

// DraftMarker marks a section the role drafted and no person made theirs.
var DraftMarker = forge.Marker("draft")

// The labels of an issue on its way to ready (docs/spec/routing.md).
const (
	LabelToRefine = "workline:to-refine"
	LabelDraft    = "workline:draft"    // the role drafted its Need or Validation
	LabelAccepted = "workline:accepted" // a person accepted the drafts: only who may triage sets a label
	LabelReady    = "workline:ready"
	// The tester's state, between refined and ready (ADR-0059): set by
	// the product owner where the project routes the tester.
	LabelNeedsTests = "workline:needs-tests"
	// The developer's claim, routing's doing state (ADR-0054): GitHub
	// assigns no issue to an App, so it is a label on every forge.
	LabelDoing = "workline:developing"
	// A state no role leaves alone: its reason on the issue (ADR-0059).
	LabelBlocked = "workline:blocked"
	// An open issue a person set aside: no role works on it (#1752).
	LabelParked = "workline:parked"
)

// AcceptedSays is the description of a person's yes, as the forge's list of
// labels shows it: on an issue, to what the product owner proposes
// (ADR-0038); on a pull request, to merge it, by the project's merge policy
// (ADR-0042). GitHub keeps 100 characters.
const AcceptedSays = "A person's yes: to what the product owner proposes; on a pull request, to merge it"

var EngineMarkerPattern = regexp.MustCompile(`<!-- workline:[^>]*-->`)

// EngineMarker says whether the engine wrote a comment, and its marker:
// the engine ends each of its comments with one; a person quoting one
// holds it inside, and is a person's all the same.
func EngineMarker(comment string) (string, bool) {
	last := strings.TrimSpace(comment)
	if i := strings.LastIndex(last, "\n"); i >= 0 {
		last = strings.TrimSpace(last[i+1:])
	}
	return last, EngineMarkerPattern.FindString(last) == last
}
