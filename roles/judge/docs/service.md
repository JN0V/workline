---
sources: [roles/judge/role.yaml, internal/runner/judge.go#askJudge, roles/reviewer/code/reviewer.go#askJudges]
checked: 10dd995f0
verified: agent:claude-code
---
# The judge — a service of the engine

**In one line:** not a role but a service the engine consults
([ADR-0070, amended](../../../docs/adr/0070-a-new-role-runs-from-its-files-on-a-shared-pre-and-post.md#amendment-2026-11-20-the-judge-is-an-engine-service)):
it answers one yes-or-no question a role's check cannot. Its prompts can
be overridden in `roles/judge/prompts/`. Built on 2026-10-15.

- **Asked on real use by**:
  - the documentalist: a fix it vouches for;
  - the reviewer: each important finding on a spec, never on a change,
    which [one reader](../../reviewer/docs/verifier.md) reviews alone;
  - the tester: [a broken build](../../tester/docs/build-judge.md);
  - the product owner: a closing as obsolete.
- **At the best independence** available from the agent judged: the
  judge set apart (`WORKLINE_JUDGE`), else another model, else the same
  agent in a context of its own.

A try since 2026-10-13 is told in its pull request's `## Tried`
([ADR-0043](../../../docs/adr/0043-a-try-is-told-in-its-pull-request.md)).

## Its measures (2026-11-12)

When it was counted a role, built on 2026-10-15, by the maintainer, against the three criteria of
[ADR-0036](../../../docs/adr/0036-a-roles-status-is-earned-by-written-criteria.md):

1. **Nothing buildable in Missing**: met, 2026-10-14. The judge reads
   the code it needs before saying no, on by default
   ([#362](https://github.com/JN0V/workline/issues/362)). A judge of
   another provider and each defect it let through as an evaluation case
   are parked ([#80](https://github.com/JN0V/workline/issues/80)): any
   command can already be the judge, and using one waits on a second
   provider.
2. **The main issue validated on real use**: met. The maintainer
   validated the role on 2026-10-15 from its real use:
   - its verdicts on workline's pull requests measured: 40 of 229 read
     again in the code, its "yes" right 19 of 20, its "no" 12 of 20
     ([the judge, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md));
   - the judge that reads the code it needs replayed on the same 40
     ([replayed](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md#replayed-2026-10-14)),
     on by default since
     ([ADR-0045, amended](../../../docs/adr/0045-the-judge-asks-for-the-code-it-needs.md#amendment-2026-10-14-on-by-default)).
3. **AI verdicts measured**: met on real use, 2026-10-14.
   - 40 of its 229 verdicts on workline's pull requests read again in
     the code, its "yes" right 19 of 20, its "no" 12 of 20
     ([the judge, measured](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md)).
   - Measured again on the same 40, 2026-10-14, the judge that reads
     against today's: it keeps 6 of the 8 true findings dropped and lets
     2 of 12 false ones through, shown not verified
     ([replayed](https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/research/judge-measured.md#replayed-2026-10-14));
     on by default since
     ([ADR-0045, amended](../../../docs/adr/0045-the-judge-asks-for-the-code-it-needs.md#amendment-2026-10-14-on-by-default)).
   - Also inside the other roles' measures: the documentalist's
     `drifted` cases
     ([ADR-0014](../../../docs/adr/0014-checked-is-earned-by-what-was-read.md)),
     the reviewer's bench.
   - Read again by the auditor's weekly sample, W42 to W45: of 42
     findings the judge dropped, 25 stand, 1 false, 8 unproven, 8 not
     read; no answer from the maintainer yet
     ([the count](https://github.com/JN0V/workline/issues/155#issuecomment-6265992275)).

## Built

No cases folder of its own: it is asked inside the other roles' cases.

- **A spec's finding judged**, asked its lens's question and shown the
  code its symptom lies in: reviewer's
  `spec-contradicted-judge-reads-the-code`.
- **A judge of the code asks for what it needs**, or is unsure, said:
  tester's `write-kotlin-overrides-nothing-judge-reads`,
  `write-kotlin-judge-unsure-red-unproven`,
  `green-frozen-renamed-judge-unsure-said`; its 40 measured questions kept to
  replay ([the judge's replay](../../../docs/spec/conformance/evaluation.md#the-judges-replay)).
- **A doc read against its sources, never by the voucher**:
  documentalist's `sample-never-the-voucher`,
  `sample-judge-from-the-environment`.
- **A split refused**: documentalist's `split-refused-by-the-judge`.
- **A closing as obsolete**: product owner's
  `obsolete-closed-after-silence-and-judge`,
  `obsolete-judge-disagrees-kept`.

## Missing

Nothing to build: criterion 1 still holds on 2026-11-12.

- **Parked**: a judge of another provider
  ([#80](https://github.com/JN0V/workline/issues/80)).
