---
sources:
  - roles/documentalist/role.yaml#settings.ai-max-tokens
  - roles/committer/role.yaml#settings.ai-max-seconds
  - internal/line/states/size.go#issueSeed
  - internal/forge/retry.go#retry
  - internal/line/states/budget.go#BudgetWaitMax
  - internal/runner/inputs.go#sayInputCuts
checked: bf0254ca8
verified: agent:claude-code
---
# Troubleshooting: token caps and the agent

Part of [troubleshooting](troubleshooting.md).

## Token caps and cuts

- `ai-max-tokens` (documentalist, reviewer): the run spent its cap; the rest
  waits for the next run. The reviewer leaves the commits unrecorded
  (`review-not-whole`, `lens-failed`) and says what each call used. `ai-max-calls`, `parts-max-per-run`, the product owner's
  `issues-per-run` and `code-lines-max`, the reviewer's `code-lines-max`
  size each run (each role's page). The reviewer reads a change whole,
  in parts past one call: its size is a question to the author
  (`change-size`, [in parts](../roles/reviewer/docs/parts.md)), never a cut.
- `input-cut` (a warning): the agent was given part of what the run
  reads; the line says what, how much of it, where the rest lies (a file,
  a `git` command, an item on the forge), and the setting that raises
  it, if any. An agent that reads files (`claude`) may read the files
  left out itself; when the agent could not, the line says its judgement
  did not see the rest.
- "Its task read in N parts" in the summary: the task passed the
  role's context budget, so the agent read it in parts and answered
  once on the whole. Nothing is refused for it; a smaller task costs
  fewer calls. Each part spends about one context budget of tokens: a
  task in more parts than the role's `ai-max-tokens` holds stops at that
  cap, as `size-crossed` below says.
- `part-past-window` (a warning): a part of the task is past the
  model's context window, so it was not read. The agent's answer says
  what it chose: read it in pieces, answer without it, naming it, or ask
  you. A smaller task, or a model with a larger window, avoids it.
## An issue too big

- `size-crossed`: a role's run on an issue was too big for it: it
  blocked at its token cap (`ai-max-tokens`). A task past the context
  budget is read in parts, never one; a cut alone is not one either. Never run again on the same input: the issue goes to
  Blocked, and the product owner reads it at once, to narrow its Scope,
  grant it `workline:size/large`, or leave it to you
  ([routing](spec/routing.md#the-line-of-states)).
- `size-crossed-again`, `size-crossed-own`, `size-crossed-top`: the
  same, the product owner already asked from that state, its own run too
  big, or the issue at `workline:size/x-large` already. Narrow the issue
  or split it, put `workline:size/x-large` on it (every size target ×4),
  or raise the setting the line names, then move it back by its label.
- `backstop-crossed`: the issue's runs, all roles, spent 4× its normal
  (1.6M fresh tokens at the seed), 8× at `workline:size/large`. No role
  runs on it, no review round on its pull request: the product owner is
  asked once to split it into new issues or, with no tier yet, grant it
  `workline:size/large`; if it cannot, or was asked already, it waits
  for you (`backstop-waits` on news). Put
  `workline:size/x-large` on it (16× its normal) and move it back by its
  label, or split it into new issues
  ([routing](spec/routing.md#the-line-of-states)).
- `size-tier` (info): every size target of the run multiplied by its
  issue's tier label; take it off to undo. `size-person`, `size-kept`,
  `size-once`, `split-depth`, `split-off`, `too-big-unasked`: a grant or
  a split on size dropped
  ([why](spec/backlog-acts/refine-size.md#granting-a-size)).
## The agent and its limits

- `ai-max-seconds` (committer): the rewrite took more than the 30 s it
  may; the message is refused with its reasons, as with no agent.
- `personal-setting-ignored`: your own config sets what a role does not
  let a person set; the project's stands
  ([your own config](config.md#your-own-config)).
- `review-not-whole` (reviewer): a part of the change no agent read, its
  files and why named (the agent out of reach, an answer that did not
  read); a size alone never says it. The merge waits: re-run the
  review's check on this head, or read those files and put
  `workline:accepted-whole`
  ([merge policy](engine/merge-policy.md#what-it-does)).
- `blocked-external` (exit 3): the agent's quota, a timeout, the forge or a
  repository failed. Never a verdict: run it again later. An agent call
  failed by a passing overload (a 529, a 5xx) is asked again once first,
  after a pause (`agent-asked-again`, `WORKLINE_RETRY_PAUSE`); a login
  refused (a 401) is never asked again in the run. The CI templates
  turn it into a warning, the docs listed for a person; the develop
  workflow's job fails instead
  ([an agent out of reach](usage.md#an-agent-out-of-reach)). A GitHub
  or GitLab call is tried again first ([which](#a-call-tried-again)).
- `agent-unavailable`: the agent named cannot be called; doctor says why.
  The developer's `claude` on Linux: bubblewrap or socat missing, or a
  runner that refuses its sandbox; the finding names which
  ([its agent](../roles/developer/docs/agent.md#claude)).
- `model-changed`: another model answered an alias than last time on this
  machine; said once, never blocking. The roles call exact models, which do
  not move; an alias comes from your `ai` or `--ai` (`claude:opus`), or
  from a judge: name an exact model there to stop it.

## A call tried again

- **A forge's rate limit, or a call that fails for a moment**: a read is
  tried again, 3 times in all, the wait the forge asks waited up to 60 s. A write is sent again only when the
  forge certainly did not take it; else the failure says "a write: not
  sent again", and you run it again later.
- `api-budget-low`, `api-budget-deferred` (GitHub): the job token's
  quota is nearly spent. A run of the line waits for a reset within 5
  minutes; further off, it reads and runs nothing, says the reset's time,
  and the reconciler runs the step after it.
