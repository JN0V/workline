package simulator

// red is a property a trace breaks today with an agent that always
// progresses, and the issue that holds its fix: "#n", open, or "draft:
// <name>", its issue written and not yet opened: a draft stays on its
// branch, and fails in CI (redOK), so it never reaches main.
type red struct{ prop, issue string }

// reds are, per trace, the properties it breaks today, in order: the
// first, then the first broken with those before it set aside, so a
// trace still runs to its end past a defect. The suite fails if a trace
// breaks another, or none while one is named here; a trace whose reds
// all hold is skipped, "red:" and its issues (ADR-0078, step 2,
// decision 3). A seeded run's failure is never red: under seeds, a
// trace named here is still held to the properties that hold whatever
// the agent answers, up to the tick its first one breaks. Each red
// names an engine bug: a fix of the engine alone, with the replays'
// parts files it moves, turns it green.
var reds = map[string][]red{}
