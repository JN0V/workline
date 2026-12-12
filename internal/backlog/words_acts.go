package backlog

import (
	"github.com/JN0V/workline/internal/base/scale"
	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/issue/record"
)

// HiddenLevel is the level an issue's state records for a value the role
// set in a field visible to organization members only, on a public
// repository: set, never shown (ADR-0040).
const HiddenLevel = -1

// axisOf is where the project keeps what an act sets: a priority (order)
// or an effort; false for another act.
func axisOf(c record.Proposal) (scale.Source, bool) {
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

// RecordMarker marks the report's comment holding what the role did.
func RecordMarker(role string) string { return forge.Marker("sticky=" + role + "/acts") }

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

// AgreeWord is the reply that agrees to a text proposed to a reporter: its
// first line, case, spaces and a final "." or "!" aside (ADR-0021).
const AgreeWord = "agreed"
