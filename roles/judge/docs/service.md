---
sources: [roles/judge/role.yaml, internal/runner/judge.go#askJudge, roles/reviewer/code/reviewer.go#askJudges]
checked: 10dd995f0
verified: agent:claude-code
---
# The judge — a service of the engine

**In one line:** not a role but a service the engine consults: it
answers one yes-or-no question a role's check cannot. Its prompts can
be overridden in `roles/judge/prompts/`. Built on 2026-10-15.

- **Asked on real use by**:
  - the documentalist: a doc it marks true to its sources on its own;
  - the reviewer: each important finding on a spec, never on a change,
    which [one reader](../../reviewer/docs/verifier.md) reviews alone;
  - the tester: [a broken build](../../tester/docs/build-judge.md);
  - the product owner: a closing as obsolete.
- **At the best independence** available from the agent judged: the
  judge set apart (`WORKLINE_JUDGE`), else another model, else the same
  agent in a context of its own.

Each try is told in its pull request.

## How well it judges

- **Measured on workline's own pull requests**, its verdicts read again
  in the code, when it judged the reviewer's findings on a change: its
  yes was nearly always right, its no less often; reading the code it
  needed before saying no kept most of the true findings it had
  dropped. The tester's judge may still ask to read the code.
- **Read again each week**: the auditor's sample re-checks acts it
  passed on, for a person to agree or contest
  ([the auditor](../../auditor/README.md)).

## Built

No cases folder of its own: it is asked inside the other roles' cases.

- **A spec's finding judged**, asked its lens's question and shown the
  code its symptom lies in: reviewer's
  `spec-contradicted-judge-reads-the-code`.
- **A judge of the code asks for what it needs**, or is unsure, said:
  tester's `write-kotlin-overrides-nothing-judge-reads`,
  `write-kotlin-judge-unsure-red-unproven`,
  `green-frozen-renamed-judge-unsure-said`; its measured questions kept
  to replay ([the judge's replay](../../../docs/spec/conformance/evaluation.md#the-judges-replay)).
- **A doc read against its sources, never by the voucher**:
  documentalist's `sample-never-the-voucher`,
  `sample-judge-from-the-environment`.
- **A size weighed, never refused on its own**: a fix grown past a tenth
  of its doc, a split's long pointer, a dedupe's reworded line, the
  proposal kept when no judge answers: documentalist's
  `patch-grown-past-a-tenth-weighed`, `patch-grown-untrue-refused`,
  `patch-grown-no-judge-said`, `split-a-page-long-pointer-weighed`.
- **A closing as obsolete**: product owner's
  `obsolete-closed-after-silence-and-judge`,
  `obsolete-judge-disagrees-kept`.

## Missing

Nothing to build.

- **Parked**: a judge from another provider; any command can be the
  judge already.
