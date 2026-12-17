// Package inputname names the inputs the line gives a role's run.
package inputname

// DraftInput is the input saying a merge request is a draft, `true`, or
// not, `false`: the templates pass it on every run (#359). A draft gets no
// agent (docs/adr/0050-each-act-has-its-moment-and-a-wait-budget.md): every role runs as with none, told the agent waits
// for it to be marked ready (WORKLINE_AI_WAITS=ready), and the run says so
// (Result.AIWaits). A draft never merges (docs/adr/0042-the-engine-merges-by-the-projects-policy.md): what it skips holds
// nothing back from the run on ready.
const DraftInput = "draft"

// Inputs the line gives the product owner it wakes on a blocked issue
// (docs/adr/0059-an-issue-moves-by-its-state-each-step-wakes-the-next.md, amended): what is new on it, and the state it was blocked
// from ("" unknown); with SizeInput, the role whose run was too big for
// it, the product owner asked on the issue's size (docs/adr/0064-size-is-a-target-not-a-wall.md, step 3).
const (
	RevisitInput     = "revisit"
	RevisitFromInput = "revisit-from"
	SizeInput        = "size"
)

// SizePredicted is SizeInput's value on a bug the product owner predicted
// past its normal at refine and readied for its tests first (#1212): no
// run crossed it; its tests written, its split is asked before the
// developer takes it.
const SizePredicted = "prediction"

// SizeTierInput is the input the line gives every run on an issue with
// a size tier (docs/adr/0064-size-is-a-target-not-a-wall.md, §3): large or x-large. Every size target of the
// run — its token cap, its context budget, the code and change given at
// once (role.TieredSettings) — is multiplied by the tier's factor.
const SizeTierInput = "size-tier"

// FailedInput is the input the line gives a step it runs again after a
// machine error: what failed, said at the end of the agent's task
// (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, §6).
const FailedInput = "failed"

// NeedsInput is the input the line gives a role it runs again at once
// for the code its agent said it lacked: the paths, comma-separated
// (docs/adr/0063-every-open-issue-is-due-waiting-or-done.md, §6).
const NeedsInput = "needs"

// ReadyInput says whether a merge request's run is the one at ready,
// `true`, or a push after it, anything else; the templates pass it on every
// run. A role whose agent judges once, at ready (`merge-request-ai:
// ready`, the documentalist, docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md), runs as with none on a push after
// it, told so (WORKLINE_AI_WAITS=judged-at-ready). Unsaid, a run is at
// ready: a person's own run asks the agent.
const ReadyInput = "ready"

// WeighInput is the input the line gives the product owner it wakes on
// an issue where a count or a clock crossed — a state at its WIP number,
// an age, a delay: the question its agent weighs, what each answer does
// said in it. Its `weigh` act answers; the line acts on that answer,
// never on the number alone.
const WeighInput = "weigh"

// CountInput is given with WeighInput where what crossed is a count far
// past (internal/line/states/overrun.go): its name. Asked on it, the
// product owner may rewrite the issue's Scope, to the target meant or a
// new estimate, as on its size; asked on anything else, it may not.
const CountInput = "count"
