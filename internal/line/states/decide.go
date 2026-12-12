package states

import (
	"time"

	"github.com/JN0V/workline/internal/forge"
	"github.com/JN0V/workline/internal/line/states/routing"
)

// stepFacts is what decide reads of one issue's step: the facts stepOf
// gathers first, values, and later, what decide asks of the forge on the
// branches that read it.
type stepFacts struct {
	cfg *routing.Config
	is  forge.Issue
	// s: the state its labels put it in; name: the role s wakes on it.
	s    routing.State
	name string
	// rec: the line's record of it (had: there is one); spec: the
	// reviewer's comment's hash; refused: the tester's refusal of it.
	rec     Record
	had     bool
	spec    string
	refused string
	// notes: its comments, with their authors; comments: their bodies.
	notes    []forge.Note
	comments []string
	// trail: when its state's label was put on, and its links.
	trail forge.Trail
	// person: a person's ready the line leaves in place after the
	// tester's refusal (personReady); personKept: said once already.
	person, personKept bool
	// at: the moment of the step, the clock read once.
	at time.Time
	// later answers what costs a forge call, asked on the branches that
	// read it alone: never one call more than stepOf made before the cut.
	later stepAsks
}

// stepAsks is what decide asks of the forge, each on the branch that
// reads it: a fact gathered eagerly would be a forge call more on every
// other branch. forgeAsks answers from the forge; a test answers with
// values.
type stepAsks interface {
	// timedOut: what waits on a person past the product owner's delay,
	// its key and what the line says; or waits, a wait within it
	// (timeout.go).
	timedOut(rec Record) (key, said, waits string, err error)
	// freed: why the developer's issue is free for it again, "" when it
	// is not; the record, a hop more for a claim let go (freed.go).
	freed(rec Record) (Record, string, error)
	// parent: a parent's step, its parts told; its findings added to
	// out (parent.go).
	parent(out *Result) (*stateStep, error)
	// round: the developer's open pull request on it, nil when none
	// (round.go).
	round() (*forge.MergeRequest, error)
	// room: why its step waits for room in the state after, since when
	// it waited; passed, the issues it was let past (wip.go, waits).
	room(since time.Time) (why, passed string, err error)
	// woken: the record of a step waking the developer, the issues it
	// holds then (freed.go).
	woken(now Record) (Record, error)
}
