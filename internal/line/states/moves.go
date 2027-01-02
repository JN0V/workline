package states

import "reflect"

// move is one of the line's moves that writes an issue's next record
// from the one it had.
type move int

const (
	onDue    move = iota // its state's step is due (due, record.go)
	onStale              // stale, back to refine or blocked for a person (stale.go)
	onRepro              // a bug not reproduced, back to refine or blocked (repro.go)
	onRetest             // without its tests, back to them (wip.go)
	onSeen               // first seen blocked (revisit.go)
	moveCount
)

// answer is what a move does with a field of the record.
type answer int

const (
	noAnswer    answer = iota
	keep               // as the record had it
	keepInState        // as the record had it, while the issue's state is the same
	set                // the value the move gives
	drop               // empty
)

// moves says, for each field of Record, what each move does with it. A
// new field is answered here and nowhere else (TestEveryFieldAnswered).
var moves = map[string][moveCount]answer{
	//             due, stale, repro, retest, seen
	"State":       {set, set, set, set, set},
	"Body":        {set, set, set, set, set},
	"Labeled":     {set, set, set, set, drop},
	"Hops":        {keep, keep, keep, keep, keep}, // then counted by due
	"Judged":      {keep, keep, keep, keep, keep}, // then counted by due
	"Reached":     {keep, keep, keep, keep, keep}, // then moved on by due
	"Spec":        {set, drop, drop, drop, drop},
	"Asked":       {drop, drop, drop, drop, drop},
	"Revise":      {drop, drop, drop, drop, drop},
	"Waits":       {drop, drop, drop, drop, drop},
	"Stale":       {keepInState, set, drop, drop, drop}, // a stale move undone stays known in its state
	"Kept":        {keepInState, drop, drop, drop, drop},
	"From":        {drop, drop, drop, drop, keep},
	"Why":         {drop, drop, drop, drop, keep},
	"Since":       {drop, drop, drop, drop, set},
	"Talk":        {keep, keep, keep, keep, keep},
	"Closed":      {keep, keep, keep, keep, set},
	"Revisited":   {drop, drop, drop, drop, drop},
	"Retest":      {keep, drop, drop, set, drop}, // a move to its tests stays known through the states after
	"RetestKept":  {keep, drop, drop, drop, drop},
	"Person":      {keepInState, drop, drop, drop, drop}, // a person's ready kept stays known, said once; gone when the issue leaves ready
	"Timeout":     {keepInState, drop, drop, drop, drop}, // a delay passed wakes the role once in its state
	"Woke":        {drop, drop, drop, drop, drop},
	"Held":        {drop, drop, drop, drop, drop},
	"Unheld":      {drop, drop, drop, drop, drop},
	"Errors":      {drop, drop, drop, drop, drop},
	"Needs":       {drop, drop, drop, drop, drop},
	"Last":        {keep, keep, keep, keep, keep},
	"V":           {drop, drop, drop, drop, drop}, // set as it is written (writeState)
	"Given":       {drop, drop, drop, drop, drop},
	"Dropped":     {drop, drop, drop, drop, drop},
	"Unread":      {drop, drop, drop, drop, drop},
	"ReviewAgain": {drop, drop, drop, drop, drop},
	"Alone":       {drop, drop, drop, drop, drop},
	"Ran":         {drop, drop, drop, drop, drop},
	"Claim":       {drop, drop, drop, drop, drop},
	"Spent":       {keep, keep, keep, keep, keep},
	"Counted":     {keep, keep, keep, keep, keep},
	"Sized":       {keep, keep, keep, keep, keep},
	"SizeOf":      {drop, drop, drop, drop, drop},
	"Weigh":       {drop, drop, drop, drop, drop},
	"Backstop":    {drop, drop, drop, drop, drop},
	"Labels":      {set, drop, drop, drop, drop},
	"Clean":       {drop, drop, drop, drop, drop},
	"Parts":       {keep, drop, drop, drop, keep},
	"Heard":       {keep, drop, drop, drop, drop},
	"HeardLast":   {keep, drop, drop, drop, drop},
	"AnswerHeld":  {keep, drop, drop, drop, drop},
}

// carry is the record after move m of an issue whose record was rec:
// each field as moves answers, those it sets taken from given.
func carry(rec Record, m move, given Record) Record {
	was, now := reflect.ValueOf(rec), reflect.ValueOf(&given).Elem()
	same := rec.State == given.State
	for i := range was.NumField() {
		switch a := moves[was.Type().Field(i).Name][m]; {
		case a == keep, a == keepInState && same:
			now.Field(i).Set(was.Field(i))
		case a != set:
			now.Field(i).SetZero()
		}
	}
	return given
}
