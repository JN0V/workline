---
sources: [roles/reviewer/role.yaml#events, roles/reviewer/role.yaml#apart, roles/reviewer/role.yaml#duties, roles/reviewer/role.yaml#part-intentions, roles/reviewer/role.yaml#settings, roles/reviewer/role.yaml#model, cmd/workline/review.go#reviewCmd, internal/machine/adopt/adopt.go#AddReviewer, roles/reviewer/code/reviewer.go#settings, roles/reviewer/code/reviewer.go#ahead, defaults/ci/gitlab/workline.gitlab-ci.yml#workline:propose.script]
checked: 10dd995f0
verified: agent:claude-code
---
# Reviewer

```mermaid
flowchart LR
  when["<b>When</b><br/>before you push<br/>on a merge request (opt-in)<br/>on a spec"]
  role(["Reviewer"])
  finds["<b>Finds</b><br/>what the change breaks<br/>what it leaves out<br/>one reader, the code at hand"]
  asks["<b>Asks</b><br/>a choice only<br/>a person makes"]
  person["<b>Left to a person</b><br/>fix, approve, merge"]
  out["<b>Lands in</b><br/>your terminal<br/>one summary comment<br/>issues"]
  when --> role
  role --> finds --> out
  role --> asks --> out
  role --> person
```

For people: what the role does and how to set it. The AI never reads this
file. All roles: [docs/roles.md](../../docs/roles.md).

**Does**:

- reads the code a change brings before a person does, and says what it
  breaks, what the issue it closes asks and it leaves out, and what its
  author claims and it contradicts;
- on a change, has one reader read it whole, with the repository at its
  head, and say what holds the merge and what only warns
  ([the reader](docs/verifier.md));
- rules on the comments the change adds (an internal code), no agent;
  whatever else a comment says, the reader judges
  ([more](docs/run.md#12-the-range-the-rules));
- reads a spec before it is built too, a file or an issue: what is
  ambiguous, unverifiable, out of its scope, or contradicted by the code,
  through lenses, each finding quoted and checked by a judge; it asks a
  person what only a person decides; on the forge, after the product
  owner refines an issue, its findings hold the issue from `ready`
  ([a spec](docs/spec.md)).

**Does not**:

- approve, change the code or merge: the author fixes, the person merges
  ([ADR-0020](../../docs/adr/0020-the-reviewer-finds-the-engine-verifies-the-person-merges.md));
- review a change of prose for people alone (`ignore`), nor the
  versions a release tool bumps on its own pull request
  ([more](docs/run.md#12-the-range-the-rules));
- comment on, nor open an issue for, a defect outside the change.

## When, what it costs

| Event | Fired by | Reads |
|---|---|---|
| `review` | `workline review`, on your machine before you push | `base..HEAD`, by the one reader |
| `merge-request` | CI, opt-in: `workline init --review` adds it to the line; without it, the developer's fix waits for a person's yes ([why](../developer/docs/merge.md#what-each-gets-at-normal)) | a draft: the rules only, nobody asked ([more](docs/ready.md)); once ready, the one reader on the whole change, at each head bringing code it has not read |
| `spec` | `workline review --spec <file>` or `--issue <n>` | the spec, every spec lens |
| `schedule` | CI gardening, opt-in: `reviewer` after `product-owner` in the `schedule` line | the issues the product owner refined, `specs-per-run` a run, every spec lens |
| `issue` | the line of states, opt-in: `reviewer` in the `issue` line, after the product owner woke on an issue to refine | that issue's spec, at once ([line of states](../../docs/spec/routing.md#the-line-of-states)) |

- **Outputs and cost**: the findings and `out/review.json` on a machine;
  on a merge request, a comment on each important finding's line and one
  summary; a change, one call of the reader; a spec, one call for its
  lenses and a judge's call for each important finding; capped at 300000
  tokens a run ([all of it](docs/cost.md)).
- **Without AI**: the rules alone; the change is left for a person
  (`not-reviewed`, [more](docs/verdict.md#8-the-verdict-and-what-goes-wrong)).
- **Status**: [beta](../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md), released in v0.9.0; [where it stands](docs/status.md); each try in its pull request
  ([before 2026-10-13](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/roles/reviewer/docs/tried.md)).

## A run, in short

Step by step, with every rule: [a run on code](docs/run.md).

1. **The range**: `base..HEAD` on a machine, CI's range on a merge
   request; a change that is not code asks nobody.
2. **The rules** on the comments added, with no agent; while one blocks, no
   agent is asked.
3. **The record**: commits already reviewed whole are not asked again,
   rebased or not, nor pushed on before their review was written; a merge
   of the base is read for what it settled. A head with no new code asks
   nobody, but the reader on a point it holds from an earlier head. A change to what its own pipeline runs (`.github/`,
   `.workline/`) skips none.
4. **The reader**: one call reads the whole change, what its author
   says, the issues it closes and what people said on them, in the
   repository at the change's head; it answers what holds the merge and
   what warns, each at its place ([the reader](docs/verifier.md)).
5. **The verdict**: rules block; the reader's points warn until measured
   (`ai-findings`); one that blocks stands until the reader, reading
   again, no longer holds it
   ([more](docs/verdict.md#a-block-stands-until-a-commit-answers-it)). No
   answer: the change is not reviewed, and the next run asks again. On a
   merge request, each important finding on its line and one summary
   comment.

A spec is read through lenses instead: each finding quoted, found again,
and checked by a judge ([a spec](docs/spec.md)).

The run's tokens are capped and said ([the budget](docs/verdict.md#the-budget)).

## On a machine

```sh
workline review                 # main..HEAD, read whole by one reader
workline review --base develop --json
workline review --spec docs/x.md --lenses ambiguous   # a spec before it is built, one spec lens
```

The findings are printed with the tokens each call used; `out/review.json`
gives them to your agent ([more](docs/run.md#on-a-machine)).

## On a merge request

`workline init --review` adds the reviewer to the project's merge-request
line. On GitHub the proposing job needs a read token (`GH_TOKEN`,
`pull-requests: read`), which the [template](../../defaults/ci/github/workline.yml)
gives it ([more](docs/run.md#on-a-merge-request)). Each important finding is a comment on its line; one still
open is not posted again ([more](docs/lines.md)). A blocked merge request
still gets its comments ([more](docs/run.md#on-a-merge-request)).

- **What it asks**: what blocks, a commit that fixes it; what warns,
  an answer before the merge, never necessarily a fix
  ([more](docs/lines.md#what-it-asks)). A nit is on no line, listed last in the summary comment
  ([ADR-0051, cut 4](../../docs/adr/0051-a-check-sits-where-its-catch-is-worth-its-cost.md#cut-4-no-fix-round-for-nits)).
- **To hold the merge on important findings**: the forge's own
  "conversations resolved" rule ([how](docs/lines.md#what-it-asks)).
- **What the merge policy reads**: the head its summary comment names,
  and its record for a head rebased since. The developer's fix merges
  alone only once the review covers its head
  ([the merge](../developer/docs/merge.md#what-each-gets-at-normal)).
  In a GitLab merged results pipeline, the head read is the source
  branch's, not the merge commit.

The templates still start a run apart from the verdict, once for the
lenses that only warn; it asks nobody now, the reader reading on the
verdict's run ([apart](docs/apart.md)).

## Settings

- **Where**: under `roles: {reviewer: {settings: …}}` in
  `.workline/config.yaml` ([config reference](../../docs/config.md)).
- **What blocks** (`ai-findings`): one reader reads a change
  ([ADR-0078 §2](../../docs/adr/0078-the-course-to-v1-measure-first-unbridle-the-roles.md#2-unbridle-the-roles-the-engine-states-facts-only)).
  - `warn`, the default: what it would block on is shown, an Important
    that holds nothing.
  - `block`, or a map setting a change's former lens to block
    (`{correctness: block}`): it holds the merge.
  - The spec lenses, by lens, as before.
- The judge's independence on a spec (`judge-at-least`), and `forge-writes`.
- **Caps**: findings, questions, lines read and tokens a run may spend
  ([caps](docs/settings.md#caps)).
- **Gone with the lenses**: `lenses`, `lenses-per-push`,
  `commits-per-push`, `parts-max`, `diff-alone`,
  `judge-at-least-by-role`, `verifier`, `tests-lines-max`, `issues-max`.
  Still set, they are read no more, said in one warning a run.
- **Every key**, its default and what it does: [settings](docs/settings.md).
