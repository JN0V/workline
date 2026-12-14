package simulator

// red is a property a trace breaks today with an agent that always
// progresses, and the issue that holds its fix: "#n", open, or "draft:
// <name>", its issue written and not yet opened.
type red struct{ prop, issue string }

// reds are, per trace, the properties it breaks today, in order: the
// first, then the first broken with those before it set aside, so a
// trace still runs to its end past a defect. The suite fails if a trace
// breaks another, or none while one is named here; a trace whose reds
// all hold is skipped, "red:" and its issues (ADR-0078, step 2,
// decision 3). A seeded run's failure is never red: under seeds, a
// trace named here is still held to the properties that hold whatever
// the agent answers, up to the tick its first one breaks.
var reds = map[string][]red{
	// Refine, acted on, nothing more to run: the silent park after a
	// read that changed the issue, neither readied nor asked. A first
	// read that left the issue as found waits on its reporter, and a
	// spent drafts timeout on a person's yes; this one is neither. #33:
	// its question assumed in the trial, nothing waits on a person at
	// tick 0. Then the scripted person answers, the product owner
	// readies it, its tests are written, and the developer's code does
	// not build: run again on the same input (I2), then blocked for a
	// person.
	"trial-33": {{pI1, "#1070"}, {pI2, sameInput}, {pEnd, sameInput}},
	// #5: its `Draft:` Need, a person's yes on it, then its tests; the
	// developer's code does not build, run again on the same input
	// (I2), then blocked for a person.
	"trial-5-fresh": {{pI2, sameInput}, {pEnd, sameInput}},
	// Replayed, the trial's product owner answers, read through the
	// engine's reader. traces/answers/<trace>/parts says where each
	// parts, and the answers left unused. #3's code named is given at
	// once, and it goes on to its tests; its developer's agent wrote no
	// code, so past claim-hours on the same body it waits on a person,
	// blocked, never run again on that input.
	"trial-3-replay": {{pEnd, "draft: replay-developer-no-code-ends-blocked"}},
	// #5 as #5 fresh: tests, then the developer run again on the same
	// input.
	"trial-5-replay": {{pI2, sameInput}, {pEnd, sameInput}},
	// The first read waits on its reporter, who answers; the product
	// owner's next answer refines its Scope and readies nothing, then
	// the silent park as #33's: the spec reviewer that woke it again in
	// the trial is not on the simulator's line.
	"trial-19-replay": {{pI1, "#1070"}, {pEnd, "#1070"}},
	"trial-20-replay": {{pI1, "#1070"}, {pEnd, "#1070"}},
	"trial-36-replay": {{pI1, "#1070"}, {pEnd, "#1070"}},
	// The product owner names WebUI.h, given at once in its step; its
	// text on top, a person's edit of the import, is its Need (#2554).
	// Then the same silent park after an acting read.
	"trial-37-replay": {{pI1, "#1070"}, {pEnd, "#1070"}},
	// #33: its first answer names its heap suite and asks its reporter,
	// both taken. The scripted person answers each question and wait;
	// the trial's answers spent, it goes to its tests, and the
	// developer's code does not build: run again on the same input
	// (I2), then blocked.
	"trial-33-replay": {{pI2, sameInput}, {pEnd, sameInput}},
	// #35: given the folder it named, the product owner's next answer
	// quotes nothing and drafts nothing (#1875); the scripted person
	// answers the wait, and its read after acts: the silent park.
	"trial-35-replay": {{pI1, "#1070"}, {pEnd, "#1070"}},
}

// sameInput: the developer run again on the same input after its code
// did not build.
const sameInput = "draft: developer-run-again-on-same-input"
