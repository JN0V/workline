---
sources: [roles/reviewer/role.yaml#events, roles/reviewer/role.yaml#apart, roles/reviewer/role.yaml#duties, roles/reviewer/role.yaml#part-intentions, roles/reviewer/role.yaml#settings, cmd/workline/main.go#reviewCmd, internal/machine/adopt/adopt.go#AddReviewer, roles/reviewer/code/reviewer.go#settings, roles/reviewer/code/reviewer.go#ahead, defaults/ci/gitlab/workline.gitlab-ci.yml#workline:propose.script]
checked: e81df7b34
verified: agent:claude-code
---
# Settings

Part of [the reviewer](../README.md). Under `roles: {reviewer: {settings: …}}` in `.workline/config.yaml`
([config reference](../../../docs/config.md)); defaults from role.yaml:

| Key | Default | |
|---|---|---|
| `base` | `main` | where `workline review` starts without `--base` |
| `ignore` | `docs/**`, and `README`, `LICENSE`, `COPYING`, `CHANGELOG` in any folder, bare or ending `.md`, `.rst`, `.txt` | prose for people only, by place or exact name, never by extension nor prefix (a `.txt` or `.md` file may be a build file or an agent's instruction; `README_gen.go` is code); a change touching only these asks nobody; beside code, the reader is given their names (50 at most, the rest counted), not their diff |
| `pipeline-paths` | none | what else the merge request's own pipeline runs, besides `.github/`, `.gitlab-ci.yml` and `.workline/`, as `[ci/, scripts/ci/]`: a change to it skips no commit on the record ([more](run-record.md#3-the-record)) |
| `lenses-together` | `true` | the lenses of a run in one call; `false`: a call each |

**Gone** with the lenses one reader replaced
([ADR-0078](../../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md)):
`lenses`, `lenses-per-push`, `commits-per-push`, `parts-max`, `diff-alone`,
`judge-at-least-by-role`, `verifier`, `comment-block-max`, `story-words`,
`tests-lines-max`, `issues-max`. And `diff-lines-max`, the cut the
reader's change once had: it reads the whole change now
([in parts](parts.md) past one call).
A project still setting one is told so (`setting-gone`, a warning); the
run goes on.

## Specs, and comments added

| Key | Default | |
|---|---|---|
| `spec-lenses` | `[ambiguous, unverifiable, out-of-scope, contradicted]` | the lenses a spec is read through |
| `spec-rounds` | `5` | on the forge: reviews in a row leaving a finding open, then a question to a person (1 to 20 expected) |
| `specs-per-run` | `5` | on the forge: the specs a run reads, the rest at the next run (1 to 20 expected; [a spec](spec-forge.md)) |
| `internal-code` | `warn` | a code internal to the project (the committer's lists) in a comment the change adds; `block`, here or in `enforce`: no agent is asked until it is reworded; any other value refuses the run, said (`setting-invalid`) |

- **A count out of its range** never stops the review: it is said
  (`setting-out-of-range`) and the review runs. Above 20, as set; below
  1, with 1. `code-lines-max` below 1 reads as its default, 600.

## What blocks, and who judges

| Key | Default | |
|---|---|---|
| `ai-findings` | `warn` | `block`: the reader's holds block; by lens, `{verifier: block}` (the rule on each of the reader's findings) or one of a change's former lenses set to block does too (`{correctness: block}`); a lens of the project's own is said read no more: set to block, it makes the reader's holds block, the reader standing in for it, and a block it recorded before goes once the reader reads the head ([#2811](https://github.com/JN0V/workline/issues/2811)) |
| `judge-at-least` | `context` | `model` or `provider`: the judge's independence |
| `forge-writes` | `true` | `false`: no comment, on a line or the summary, nor issue: the verdict only |
| `finder-hint` | `true` | each spec lens is told about how many candidates a spec of its size holds: a hint, never a quota nor a floor on what is shown |

- **`ai-findings` by lens**: a lens not named warns; of findings on one
  line, a verified one from a blocking lens leads. A lens saying
  `severity: nit`, simplicity, warns whatever `ai-findings` says.

## Caps

What a run may read and write, and spend. On the line's run on an
issue, the issue's size tier multiplies `size-indicator-lines`,
`code-lines-max` and `ai-max-tokens`
([size tier](../../../docs/spec/routing.md#once-a-state-the-record)):

| Key | Default | |
|---|---|---|
| `findings-weigh-at` | `10` | the findings a review usually holds: past it, the reader, or a spec's lens, weighs which matter most, gives those and says what it left and why; nothing it gives is cut |
| `questions-weigh-at` | `3` | the questions for a person a spec's review usually holds: past it, the lens weighs which a person must decide and says what it left; none it gives is cut |
| `size-indicator-lines` | `1500` | lines a change adds and removes, context aside, past which the review asks its author whether it could be split (`change-size`); a question only: the change is read whole, [in parts](parts.md) past one call, and it holds nothing; `0`: never asked |
| `code-lines-max` | `600` | lines of changed files a lens is given whole; the others by their hunks |
| `judge-lines-max` | `200` | lines of code a judge is shown, the rest named; `0`: the 31 lines around the cause |
| `testimony-lines-max` | `1000` | lines of what the author says: every commit's message, whole, and the merge request; a far guardrail |
| `issue-lines-max` | `160` | lines of the issues the change closes (Need, Example, Steps, Validation, Verification, Scope); also, for the reader, of the people's comments on them and on the merge request, and of the tester's answers |
| `ai-max-tokens` | `300000` | tokens a run may spend, all calls; the call crossing it is paid, and a change read in parts is read to its last part; `0`: no cap |
| `spec-lines-max` | `300` | lines of a spec given; the rest cut, said |
