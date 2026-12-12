package backlog

import (
	"regexp"
	"strings"

	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/forge"
)

// HiddenLevel is the level an issue's state records for a value the role
// set in a field visible to organization members only, on a public
// repository: set, never shown (ADR-0040).
const HiddenLevel = -1

// axisOf is where the project keeps what an act sets: a priority (order)
// or an effort; false for another act.
func axisOf(c Proposal) (scale.Source, bool) {
	switch c.Do {
	case "order":
		return scale.Used.Priority, true
	case "effort":
		return scale.Used.Effort, true
	}
	return scale.Source{}, false
}

// onceSaid says a level the role set, as say does; one recorded hidden,
// never shown.
func onceSaid(l int, say func(int) string) string {
	if l == HiddenLevel {
		return scale.HiddenSaid
	}
	return say(l)
}

// Modes of an act.
const (
	Act     = "act"
	Propose = "propose"
	Off     = "off"
)

// StateMarker marks the comment holding an issue's state.
func StateMarker(role string) string { return forge.Marker("sticky=" + role + "/state") }

// RecordMarker marks the report's comment holding what the role did.
func RecordMarker(role string) string { return forge.Marker("sticky=" + role + "/acts") }

// ReportTitle is the title of the role's report issue.
func ReportTitle(role string) string { return "Backlog — " + strings.ReplaceAll(role, "-", " ") }

// Kinds are the intentions that are acts on the backlog.
var Kinds = []string{"open", "close", "keep", "sources", "milestone", "order", "effort", "kind", "size", "refine", "ready", "unready", "unblock", "blocked", "ask", "assume", "split", "rename", "depend", "undepend"}

// theirs are the acts an outsider's issue is proposed for, not done: it is
// theirs (ADR-0018).
var theirs = map[string]string{"ready": "moving it to ready", "split": "splitting it", "rename": "renaming it"}

// moves are the acts that move an issue in the backlog's order: capped
// together, at a share of the open issues a run (ADR-0018).
var moves = []string{"milestone", "order", "effort"}

// bookkeeping are the acts that file an issue without refining it: one
// left with these alone is said on it, as one left with nothing (#951).
var bookkeeping = []string{"milestone", "order", "effort", "kind", "rename", "depend", "undepend"}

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

// AgreeWord is the reply that agrees to a text proposed to a reporter: its
// first line, case, spaces and a final "." or "!" aside (ADR-0021).
const AgreeWord = "agreed"
